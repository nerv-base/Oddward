// SPDX-License-Identifier: GPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/cnlogin/accounts"
	"github.com/nerv-base/Oddward/internal/cnlogin/cnproto"
	"github.com/nerv-base/Oddward/internal/cnlogin/laohu"
	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
	"github.com/nerv-base/Oddward/internal/cnlogin/weboverlay"
	"github.com/nerv-base/Oddward/internal/process"
)

var (
	// ErrClosed reports use of a closed plan or session.
	ErrClosed = errors.New("cnlogin/session: closed")
)

// Accounts is the saved-account surface the login flow needs. *accounts.Store
// implements it.
type Accounts interface {
	List() ([]accounts.Account, int, error)
	Unlock(id string) (accounts.Secret, error)
	Last() (string, error)
	SetLast(id string) error
	Rename(id, label string) error
	Remove(id string) error
	Prepare(a accounts.Account, s accounts.Secret) (accounts.Pending, error)
	NoticeAcknowledged(revision int) (bool, error)
	AcceptNotice(revision int) error
}

// HostEventKind classifies one game-to-host event. The values mirror
// sdkhost.EventKind but keep the session testable without the Windows layer.
type HostEventKind uint8

const (
	HostRegistered HostEventKind = iota + 1
	HostQuery
	HostOpenURL
	HostGamesUserInfo
	HostActivitySetup
	HostWebViewControl
	HostJSResponse
	HostLoginRequested
	HostLogout
	HostFailure
)

// HostEvent is one decoded game-to-host event.
type HostEvent struct {
	Kind HostEventKind
	// Key is the registration-derived application key (HostRegistered).
	Key laohu.AppKey
	// ConfigKey decrypts ResData\1289.dat (HostRegistered). It is the app-key
	// tail the registration frame carried.
	ConfigKey [16]byte
	// Query carries the game's pre-login query (HostQuery).
	Query cnproto.Query
	// OpenURL carries a validated in-game web event URL (HostOpenURL).
	OpenURL cnproto.OpenURLRequest
	// Payload carries JSON for HostGamesUserInfo (op 0x73) or HostActivitySetup (op 0xA5).
	Payload []byte
	// WebControl carries an op 0x78 webview control / nativeToJs command.
	WebControl cnproto.WebViewControl
	// JSResponse carries an op 0x8E sendResponseToJs reply from the game.
	JSResponse cnproto.JSResponse
	// Err reports a protocol failure (HostFailure).
	Err error
}

// Host is the SDK IPC surface owned by the session. hostAdapter adapts
// *sdkhost.Host to it.
//
// SendLogin returns only after the game acknowledged the delivered identity.
// Closing the Events channel means observation was lost, not that the game
// exited; only Game.Wait reports a game exit.
type Host interface {
	PipeName() string
	BindGame(pid uint32, createdAt uint64) error
	Events() <-chan HostEvent
	SendLogin(ctx context.Context, id cnproto.LoginIdentity) error
	Reply(ctx context.Context, r cnproto.PreLoginReply) error
	SendWebViewOpened(ctx context.Context, identifier string) error
	SendWebViewClosed(ctx context.Context, identifier string) error
	SendJSCallGame(ctx context.Context, callbackID uint32, identifier, handlerName string, data []byte) error
	SendNativeToJSResp(ctx context.Context, seqID uint32, identifier, handlerName string, data []byte) error
	CompleteLoginRequest()
	Close() error
}

// Game is the started game process. *launch.Game implements it on Windows.
type Game interface {
	launch.GameControl
	Identity() process.Identity
	Wait(ctx context.Context) (uint32, error)
	Close() error
}

// UI is one login window. *loginui.Session implements it.
type UI interface {
	Update(ctx context.Context, m loginui.Model) error
	Events() <-chan loginui.Event
	Close() error
}

// deps is the seam between the login flow and its platform implementations.
type deps struct {
	host       Host
	game       Game
	ownsRunner func() bool
	accounts   Accounts
	ui         func(ctx context.Context, model loginui.Model) (UI, error)
	welcome    func(ctx context.Context, model loginui.Model) (UI, error)
	webUI      func(ctx context.Context, initial weboverlay.ContextData) (WebUI, error)
	loadConfig func(ctx context.Context, key [16]byte) (laohu.Config, error)
	newClient  func(ctx context.Context, cfg laohu.Config, key laohu.AppKey, deviceID string) (*laohu.Client, error)
	openURL    func(string)
	appVersion string
	osVersion  string
	now        func() time.Time
}

// Session runs one game with its login flow.
type Session struct {
	deps        deps
	gameID      process.Identity
	closeGameMu sync.Mutex

	ctx      context.Context
	cancel   context.CancelFunc
	loopDone chan struct{}

	// completions carries state mutations from worker goroutines back to the
	// loop goroutine, which owns st, ui, uiEvents and webUI.
	completions chan func()

	st              loginState
	ui              UI
	uiEvents        <-chan loginui.Event
	webUI           WebUI
	webUIEvents     <-chan weboverlay.Event
	webUnavailable  bool
	pendingWebOpen  *cnproto.OpenURLRequest
	activeWebID     string
	activeWebIsView bool

	closeOnce sync.Once
	closeErr  error
}

func newSession(d deps) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	return &Session{
		deps:        d,
		gameID:      d.game.Identity(),
		ctx:         ctx,
		cancel:      cancel,
		loopDone:    make(chan struct{}),
		completions: make(chan func()),
	}
}

// Identity returns the verified PID + CreationTime of the launched game process.
func (s *Session) Identity() process.Identity {
	if s == nil || s.deps.game == nil {
		return process.Identity{}
	}
	return s.gameID
}

// InstalledVersion returns the game version recorded for this launch session.
func (s *Session) InstalledVersion() string {
	if s == nil {
		return ""
	}
	return s.deps.appVersion
}

// Wait waits for the game to exit and stops the login flow first.
func (s *Session) Wait(ctx context.Context) (uint32, error) {
	code, err := s.deps.game.Wait(ctx)
	if err == nil {
		s.stop()
	}
	return code, err
}

// Close stops the login flow and releases the game handle and SDK host.
func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		s.stop()
		s.closeErr = errors.Join(s.deps.host.Close(), s.deps.game.Close())
	})
	return s.closeErr
}

func (s *Session) stop() {
	s.cancel()
	<-s.loopDone
}

// loop serializes all state changes: host events, login-window events and
// worker completions arrive here.
func (s *Session) loop() {
	defer close(s.loopDone)
	hostEvents := s.deps.host.Events()
	smsTicker := time.NewTicker(time.Second)
	defer smsTicker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			s.closeUI()
			// The banner and web overlay belong to this session and never outlive it.
			s.closeBanner()
			s.closeWebUI()
			s.clearPendingWeb()
			// The login state belongs to this goroutine, so the HTTP client is
			// released here rather than from Close on the caller's thread.
			if s.st.client != nil {
				s.st.client.Close()
				s.st.client = nil
			}
			s.st.key.Zero()
			s.st.webAuth.zero()
			clear(s.st.userInfoJSON)
			s.st.userInfoJSON = nil
			clear(s.st.setupJSON)
			s.st.setupJSON = nil
			s.st.cfg = laohu.Config{}
			return
		case event, ok := <-hostEvents:
			if !ok {
				hostEvents = nil
				continue
			}
			s.handleHost(event)
		case event, ok := <-s.uiEvents:
			if !ok {
				// The helper exited without a final event (for example after a
				// crash). Treat it like closing the window so a later login
				// request can open a fresh one.
				s.endAction()
				s.ui, s.uiEvents = nil, nil
				s.deps.host.CompleteLoginRequest()
				continue
			}
			s.handleUI(event)
		case event, ok := <-s.webUIEvents:
			if !ok {
				s.handleWebUIExit()
				continue
			}
			s.handleWebUI(event)
		case apply := <-s.completions:
			apply()
		case <-smsTicker.C:
			s.refreshSMS()
		}
	}
}

// async runs work on a worker goroutine and applies its result on the loop.
// work returns nil when it has nothing to apply.
func (s *Session) async(work func(ctx context.Context) func()) {
	s.asyncContext(s.ctx, work)
}

// asyncContext is async with a caller-owned context, used for work the login
// window can cancel.
func (s *Session) asyncContext(ctx context.Context, work func(ctx context.Context) func()) {
	go func() {
		apply := work(ctx)
		if apply == nil {
			return
		}
		select {
		case s.completions <- apply:
		case <-ctx.Done():
		}
	}()
}

// beginAction cancels any previous login and returns a context for a new one.
// Only the loop goroutine calls it.
func (s *Session) beginAction() context.Context {
	if s.st.action != nil {
		s.st.action()
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.st.action = cancel
	return ctx
}

// endAction cancels an in-flight login and forgets it.
func (s *Session) endAction() {
	if s.st.action != nil {
		s.st.action()
		s.st.action = nil
	}
}

func (s *Session) handleHost(event HostEvent) {
	switch event.Kind {
	case HostRegistered:
		s.registered(event)
	case HostLoginRequested:
		s.loginRequested()
	case HostQuery:
		s.replyQuery(event.Query)
	case HostOpenURL:
		s.openWebURL(event.OpenURL)
	case HostGamesUserInfo:
		s.updateGamesUserInfo(event.Payload)
	case HostActivitySetup:
		s.updateActivitySetup(event.Payload)
	case HostWebViewControl:
		s.handleWebViewControl(event.WebControl)
	case HostJSResponse:
		s.handleJSResponse(event.JSResponse)
	case HostLogout:
		s.logout()
	case HostFailure:
		if s.st.client == nil {
			s.st.setupErr = event.Err
		}
		s.st.status = "与游戏的连接出现异常，登录可能不可用。"
		s.applyModel()
	}
}

func (s *Session) loginRequested() {
	// A delivered login already answers this request. The welcome banner may
	// still be on screen, so check this before the window handle.
	if s.st.delivered {
		s.deps.host.CompleteLoginRequest()
		return
	}
	if s.ui != nil {
		return
	}
	// Every request is a new login attempt: never reuse an admission decision
	// cached from an earlier delivery (the service state may have changed).
	if s.st.admission != nil {
		s.st.admission.Reset()
	}
	s.st.busy = s.st.setupErr != nil
	s.st.status = setupMessage(s.st.setupErr)
	if s.st.screen == "" || s.st.screen == "welcome" {
		s.st.screen = "phone"
	}
	if s.st.autoLogin && s.st.setupErr == nil && s.st.client != nil {
		// The launcher already selected this account; log it in without asking.
		s.st.autoLogin = false
		s.st.screen = "accounts"
		s.st.selected = s.st.lastID
		s.loginSaved(s.st.selected)
		return
	}
	s.st.autoLogin = false
	s.openUI()
}

func (s *Session) openUI() {
	model := s.model()
	ui, err := s.deps.ui(s.ctx, model)
	if err != nil {
		s.st.status = "无法打开登录窗口，请重试。"
		s.st.busy = false
		s.deps.host.CompleteLoginRequest()
		s.applyModel()
		return
	}
	s.ui = ui
	s.uiEvents = ui.Events()
	s.st.shownSMSLabel = model.SMSLabel
}

func (s *Session) closeUI() {
	s.endAction()
	s.st.pendingQuery = nil
	if s.ui == nil {
		return
	}
	_ = s.ui.Close()
	s.ui, s.uiEvents = nil, nil
	s.deps.host.CompleteLoginRequest()
}

func (s *Session) replyQuery(query cnproto.Query) {
	if query.Type != cnproto.QueryPreLogin {
		return
	}
	if s.st.preLogin == nil {
		s.st.pendingQuery = &query
		return
	}
	s.st.pendingQuery = nil
	pre := *s.st.preLogin
	reply := cnproto.PreLoginReply{Code: int32(pre.Code), ContextID: query.ContextID, Message: pre.Message, Body: pre.Body}
	ctx := s.ctx
	go func() {
		_ = s.deps.host.Reply(ctx, reply)
	}()
	// Queries can arrive after the login window closed. Keep the cached result
	// and the session context alive independently of the window's login action.
}

func (s *Session) logout() {
	s.closeUI()
	s.closeBanner()
	s.closeWebUI()
	s.clearPendingWeb()
	s.activeWebID = ""
	s.activeWebIsView = false
	s.st.webAuth.zero()
	clear(s.st.userInfoJSON)
	s.st.userInfoJSON = nil
	if s.st.admission != nil {
		s.st.admission.Reset()
	}
	if s.st.preLogin != nil {
		s.st.preLogin.Body = nil
	}
	s.st.preLogin = nil
	s.st.pendingQuery = nil
	s.st.delivered = false
	// An in-game logout is an explicit choice; the next request asks again.
	s.st.autoLogin = false
	s.st.welcome = ""
	if s.st.screen == "welcome" {
		s.st.screen = s.initialScreen()
	}
	s.st.busy = false
	s.st.status = ""
}
