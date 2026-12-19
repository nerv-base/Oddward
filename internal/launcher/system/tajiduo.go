// SPDX-License-Identifier: GPL-3.0-or-later
package system

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nerv-base/Oddward/internal/checkin"
	"github.com/nerv-base/Oddward/internal/cnlogin/accounts"
	"github.com/nerv-base/Oddward/internal/curtain"
	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/gacha"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/tajiduo"
)

const (
	defaultTajiduoCloseGrace  = 3 * time.Second
	defaultTajiduoDetachGrace = 5 * time.Second
)

// TajiduoBackend serializes staged links and local attachment commits. Secrets
// stay here and inside Session; no raw error is returned across the UI boundary.
type TajiduoBackend struct {
	mu               sync.Mutex
	ctx              context.Context
	cancel           context.CancelFunc
	commitCtx        context.Context
	commitCancel     context.CancelFunc
	generation       uint64
	db               *database.DB
	accounts         *accounts.Store
	client           *tajiduo.Client
	archives         *WishArchives
	checkin          *checkin.Store
	sessions         map[string]*tajiduoLink
	devices          map[string]string
	keepaliveCfg     KeepaliveConfig
	keepaliveStarted bool
	keepaliveID      string
	keepaliveGen     uint64
	keepaliveCancel  context.CancelFunc
	keepaliveWG      sync.WaitGroup
	onStateChange    func()
	closeGrace       time.Duration
	refreshMu        sync.Mutex
	closed           bool
	refreshWG        sync.WaitGroup
	closeOnce        sync.Once
	closeDone        chan struct{}

	curtainMu        sync.Mutex
	curtainHTTP      *http.Client
	curtainURL       string
	curtainWeights   curtain.Weights
	curtainWeightsAt time.Time
	curtainRetryAt   time.Time
}
type tajiduoLink struct {
	session   *tajiduo.Session
	ledger    chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	busy      bool
	committed bool
	roles     []launcher.WishLinkRole
}

var _ launcher.WishLinkBackend = (*TajiduoBackend)(nil)
var _ launcher.TajiduoSessionBackend = (*TajiduoBackend)(nil)

func NewTajiduoBackend(db *database.DB, store *accounts.Store, client *tajiduo.Client, archives *WishArchives, records *checkin.Store) *TajiduoBackend {
	ctx, cancel := context.WithCancel(context.Background())
	commitCtx, commitCancel := context.WithCancel(context.Background())
	return &TajiduoBackend{
		ctx:          ctx,
		cancel:       cancel,
		commitCtx:    commitCtx,
		commitCancel: commitCancel,
		db:           db,
		accounts:     store,
		client:       client,
		archives:     archives,
		checkin:      records,
		sessions:     map[string]*tajiduoLink{},
		devices:      map[string]string{},
		keepaliveCfg: DefaultKeepaliveConfig(),
		closeDone:    make(chan struct{}),
	}
}
func tajiduoFailure(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	kind := state.WishLinkStorage
	switch {
	case errors.Is(err, tajiduo.ErrAuthExpired), errors.Is(err, tajiduo.ErrNeedsRelink):
		kind = state.WishLinkAuth
	case errors.Is(err, tajiduo.ErrProtocolChanged):
		kind = state.WishLinkProtocol
	case errors.Is(err, tajiduo.ErrChallengeRequired):
		kind = state.WishLinkChallenge
	case errors.Is(err, tajiduo.ErrNetwork):
		kind = state.WishLinkNetwork
	case errors.Is(err, tajiduo.ErrIdentityMismatch), errors.Is(err, accounts.ErrTajiduoMismatch):
		kind = state.WishLinkMismatch
	case errors.Is(err, tajiduo.ErrNoBoundRole):
		kind = state.WishLinkNoRole
	case errors.Is(err, tajiduo.ErrInvalidInput):
		kind = state.WishLinkInvalid
	}
	return launcher.WishLinkError{Kind: kind}
}
func (b *TajiduoBackend) current(ctx context.Context, id string) error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.accounts == nil || b.client == nil {
		return tajiduo.ErrInvalidInput
	}
	last, err := b.accounts.Last()
	if err != nil {
		return err
	}
	if id == "" || last != id {
		return tajiduo.ErrIdentityMismatch
	}
	return nil
}
func toAccountGrant(g tajiduo.Grant) accounts.TajiduoGrant {
	return accounts.TajiduoGrant{DeviceID: g.DeviceID, CenterUID: g.CenterUID, RefreshToken: g.RefreshToken, LaohuUserID: g.LaohuUserID, RoleID: g.RoleID}
}
func fromAccountGrant(g accounts.TajiduoGrant) tajiduo.Grant {
	return tajiduo.Grant{DeviceID: g.DeviceID, CenterUID: g.CenterUID, RefreshToken: g.RefreshToken, LaohuUserID: g.LaohuUserID, RoleID: g.RoleID}
}
func (b *TajiduoBackend) beginRefresh() (func(), bool) {
	b.refreshMu.Lock()
	defer b.refreshMu.Unlock()
	if b.closed {
		return nil, false
	}
	b.refreshWG.Add(1)
	return b.refreshWG.Done, true
}

func (b *TajiduoBackend) detachCommitContext(lifecycleCtx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(b.commitCtx, timeout)
	if lifecycleCtx == nil || defaultTajiduoDetachGrace >= timeout {
		return ctx, cancel
	}
	var (
		mu    sync.Mutex
		timer *time.Timer
		done  bool
	)
	stopAfter := context.AfterFunc(lifecycleCtx, func() {
		mu.Lock()
		if !done {
			timer = time.AfterFunc(defaultTajiduoDetachGrace, cancel)
		}
		mu.Unlock()
	})
	return ctx, func() {
		stopAfter()
		mu.Lock()
		done = true
		if timer != nil {
			timer.Stop()
		}
		mu.Unlock()
		cancel()
	}
}

func (b *TajiduoBackend) Close() {
	b.closeOnce.Do(func() {
		defer close(b.closeDone)
		b.refreshMu.Lock()
		b.closed = true
		b.refreshMu.Unlock()

		b.cancel()
		b.mu.Lock()
		b.stopKeepaliveLocked()
		b.mu.Unlock()
		b.keepaliveWG.Wait()

		done := make(chan struct{})
		go func() {
			b.refreshWG.Wait()
			close(done)
		}()
		grace := b.closeGrace
		if grace <= 0 {
			grace = defaultTajiduoCloseGrace
		}
		timer := time.NewTimer(grace)
		select {
		case <-done:
			timer.Stop()
		case <-timer.C:
			b.commitCancel()
			<-done
		}
		b.commitCancel()
	})
	<-b.closeDone
}

func (b *TajiduoBackend) discardLocked(id string) {
	if link := b.sessions[id]; link != nil {
		link.cancel()
		delete(b.sessions, id)
	}
	delete(b.devices, id)
}

func (b *TajiduoBackend) selectLocked(id string) {
	for previous := range b.sessions {
		if previous != id {
			b.discardLocked(previous)
		}
	}
	for previous := range b.devices {
		if previous != id {
			b.discardLocked(previous)
		}
	}
}

func (b *TajiduoBackend) AccountChanged() {
	b.mu.Lock()
	if b.accounts != nil {
		if id, err := b.accounts.Last(); err == nil {
			b.generation++
			b.selectLocked(id)
		}
	}
	b.mu.Unlock()
	b.reconcileKeepalive()
}

func (b *TajiduoBackend) installLocked(id string, grant tajiduo.Grant, initial tajiduo.Access, committed bool) *tajiduoLink {
	b.discardLocked(id)
	ctx, cancel := context.WithCancel(b.ctx)
	link := &tajiduoLink{ctx: ctx, cancel: cancel, committed: committed, ledger: make(chan struct{}, 1)}
	opts := tajiduo.SessionOptions{
		InitialAccess: initial,
		LifecycleCtx:  ctx,
		CommitCtx:     b.commitCtx,
		BeginRefresh:  b.beginRefresh,
	}
	if committed {
		opts.LockRefresh = func(ctx context.Context) (func(), error) {
			return b.accounts.LockTajiduoRefresh(ctx, id)
		}
		opts.Reload = func(ctx context.Context, _ tajiduo.Grant) (tajiduo.Grant, error) {
			if err := b.current(ctx, id); err != nil {
				return tajiduo.Grant{}, err
			}
			saved, err := b.accounts.UnlockTajiduo(id)
			defer saved.Wipe()
			if errors.Is(err, accounts.ErrNoTajiduo) || errors.Is(err, accounts.ErrCorrupt) {
				return tajiduo.Grant{}, tajiduo.ErrNeedsRelink
			}
			return fromAccountGrant(saved), err
		}
		opts.Recover = func(ctx context.Context, expired tajiduo.Grant) (tajiduo.Grant, tajiduo.Access, error) {
			return b.recoverGrant(ctx, id, link, expired)
		}
		opts.PersistRecovered = func(expired, recovered tajiduo.Grant) error {
			// CAS inside RecoverTajiduo enforces attachment existence, identity,
			// role and prior refreshToken match; persist even if lifecycle
			// cancelled so a freshly minted session is not discarded.
			return b.accounts.RecoverTajiduo(id, expired.RefreshToken, toAccountGrant(recovered))
		}
	}
	link.session = tajiduo.NewSessionWithOptions(b.client, grant, func(next tajiduo.Grant) error {
		if !committed {
			return ctx.Err()
		}
		// CAS inside UpdateTajiduoIfMatch blocks unlinked or replaced
		// attachments while allowing an already-rotated token to persist even
		// after an account switch or shutdown cancels link.ctx.
		return b.accounts.UpdateTajiduoIfMatch(id, link.session.Grant().RefreshToken, toAccountGrant(next))
	}, opts)
	b.sessions[id] = link
	return link
}

func (b *TajiduoBackend) isActiveLink(id string, link *tajiduoLink) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sessions[id] == link
}

// recoverGrant performs a single opt-in credential recovery for an expired
// Refresh Token, strictly bound to the same saved account, user-center
// identity, and already-bound role. It never sends SMS, never rebinds roles,
// and stops on challenge, rejection, mismatch, or persistence failure.
func (b *TajiduoBackend) recoverGrant(ctx context.Context, id string, link *tajiduoLink, expired tajiduo.Grant) (tajiduo.Grant, tajiduo.Access, error) {
	if !b.autoRecoverEnabled(ctx, id) {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrAuthExpired
	}
	if !b.isActiveLink(id, link) {
		return tajiduo.Grant{}, tajiduo.Access{}, context.Canceled
	}
	if err := b.current(ctx, id); err != nil {
		return tajiduo.Grant{}, tajiduo.Access{}, err
	}
	if expired.RoleID == "" {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrNoBoundRole
	}
	if expired.CenterUID == "" || expired.LaohuUserID == "" {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrInvalidInput
	}
	secret, err := b.accounts.Unlock(id)
	if err != nil {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrAuthExpired
	}
	defer secret.Wipe()
	if secret.ChannelUID != expired.LaohuUserID {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrIdentityMismatch
	}
	grant, access, err := b.client.ExchangeGameCredentialWithAccess(ctx, secret.ChannelToken, secret.ChannelUID, strings.ToUpper(secret.DeviceID))
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded),
			errors.Is(err, tajiduo.ErrNetwork), errors.Is(err, tajiduo.ErrChallengeRequired),
			errors.Is(err, tajiduo.ErrProtocolChanged):
			return tajiduo.Grant{}, tajiduo.Access{}, err
		default:
			return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrAuthExpired
		}
	}
	if grant.LaohuUserID != expired.LaohuUserID || grant.CenterUID != expired.CenterUID {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrIdentityMismatch
	}
	// Read-only role verification: confirm the server still has the exact bound role;
	// never call BindRole and never silently switch roles. Detach from lifecycle
	// cancellation (bounded by detachGrace / commitCtx) because the exchange
	// already succeeded on the server and its refresh token should be persisted.
	rolesCtx, cancelRoles := b.detachCommitContext(ctx, 20*time.Second)
	roles, err := b.client.Roles(rolesCtx, access)
	cancelRoles()
	if err != nil {
		return tajiduo.Grant{}, tajiduo.Access{}, err
	}
	if roles.BoundRoleID == "" {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrNoBoundRole
	}
	if roles.BoundRoleID != expired.RoleID {
		return tajiduo.Grant{}, tajiduo.Access{}, tajiduo.ErrIdentityMismatch
	}
	grant.RoleID = expired.RoleID
	access.RoleID = expired.RoleID
	return grant, access, nil
}

func (b *TajiduoBackend) savedLink(ctx context.Context, id string) (*tajiduoLink, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.savedLinkLocked(ctx, id)
}

func (b *TajiduoBackend) savedLinkLocked(ctx context.Context, id string) (*tajiduoLink, error) {
	if err := b.current(ctx, id); err != nil {
		return nil, err
	}
	b.selectLocked(id)
	link := b.sessions[id]
	if link != nil && !link.committed {
		return nil, accounts.ErrNoTajiduo
	}
	saved, err := b.accounts.UnlockTajiduo(id)
	if err != nil {
		if link != nil {
			b.discardLocked(id)
		}
		return nil, err
	}
	defer saved.Wipe()
	grant := fromAccountGrant(saved)
	if link != nil && link.session.MatchesGrant(grant) {
		return link, nil
	}
	return b.installLocked(id, grant, tajiduo.Access{}, true), nil
}

func (link *tajiduoLink) request(ctx context.Context) (context.Context, func()) {
	request, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(link.ctx, cancel)
	return request, func() { stop(); cancel() }
}

func (b *TajiduoBackend) Status(ctx context.Context) (launcher.WishLinkStatus, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out launcher.WishLinkStatus
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if b.accounts == nil {
		return out, nil
	}
	id, err := b.accounts.Last()
	if err != nil {
		return out, tajiduoFailure(err)
	}
	b.selectLocked(id)
	out.AccountID = id
	if id == "" {
		return out, nil
	}
	g, err := b.accounts.UnlockTajiduo(id)
	if errors.Is(err, accounts.ErrNoTajiduo) {
		if link := b.sessions[id]; link != nil && link.committed {
			b.discardLocked(id)
		}
		return out, nil
	}
	if errors.Is(err, accounts.ErrCorrupt) {
		// A damaged attachment stays recoverable: offer a relink instead of
		// failing the whole status query, which would hide the entry point.
		out.NeedsRelink = true
		return out, nil
	}
	if err != nil {
		return out, tajiduoFailure(err)
	}
	defer g.Wipe()
	out.Linked, out.RoleID = true, g.RoleID
	if link := b.sessions[id]; link != nil && link.committed && link.session.MatchesGrant(fromAccountGrant(g)) {
		out.NeedsRelink = link.session.NeedsRelink()
	}
	out.AutoRecover, out.Keepalive = b.loadSessionPrefs(ctx, id)
	return out, nil
}
func (b *TajiduoBackend) SendSMS(ctx context.Context, id, phone string) error {
	if err := b.current(ctx, id); err != nil {
		return tajiduoFailure(err)
	}
	return tajiduoFailure(b.client.SendSMS(ctx, phone))
}
func (b *TajiduoBackend) Login(ctx context.Context, id, phone, code string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.current(ctx, id); err != nil {
		return tajiduoFailure(err)
	}
	device := b.devices[id]
	old, err := b.accounts.UnlockTajiduo(id)
	if err == nil {
		device = old.DeviceID
		old.Wipe()
	} else if !errors.Is(err, accounts.ErrNoTajiduo) && !errors.Is(err, accounts.ErrCorrupt) {
		// A damaged attachment cannot supply a device id; relinking starts a
		// fresh one and replaces the attachment on completion.
		return tajiduoFailure(err)
	}
	if device == "" {
		device, err = accounts.NewTajiduoDeviceID()
		if err != nil {
			return tajiduoFailure(err)
		}
		b.devices[id] = device
	}
	b.generation++
	generation := b.generation
	b.mu.Unlock()
	g, initial, err := b.client.LoginSMSWithAccess(ctx, phone, code, device)
	b.mu.Lock()
	if err != nil {
		return tajiduoFailure(err)
	}
	secret, err := b.accounts.Unlock(id)
	if err != nil {
		return tajiduoFailure(err)
	}
	defer secret.Wipe()
	if g.LaohuUserID != secret.ChannelUID {
		return tajiduoFailure(tajiduo.ErrIdentityMismatch)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if generation != b.generation || b.current(ctx, id) != nil {
		return context.Canceled
	}
	b.installLocked(id, g, initial, false)
	return nil
}
func (b *TajiduoBackend) LoginSaved(ctx context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.current(ctx, id); err != nil {
		return tajiduoFailure(err)
	}
	secret, err := b.accounts.Unlock(id)
	if err != nil {
		return tajiduoFailure(err)
	}
	defer secret.Wipe()
	b.generation++
	generation := b.generation
	b.mu.Unlock()
	g, initial, err := b.client.ExchangeGameCredentialWithAccess(ctx, secret.ChannelToken, secret.ChannelUID, strings.ToUpper(secret.DeviceID))
	b.mu.Lock()
	if err != nil {
		switch {
		case errors.Is(err, tajiduo.ErrNetwork), errors.Is(err, tajiduo.ErrChallengeRequired), errors.Is(err, tajiduo.ErrProtocolChanged):
			return tajiduoFailure(err)
		default:
			return launcher.WishLinkError{Kind: state.WishLinkGameCredential}
		}
	}
	if g.LaohuUserID != secret.ChannelUID {
		return launcher.WishLinkError{Kind: state.WishLinkGameCredential}
	}
	if generation != b.generation || b.current(ctx, id) != nil {
		return context.Canceled
	}
	b.installLocked(id, g, initial, false)
	return nil
}

func (b *TajiduoBackend) Roles(ctx context.Context, id string) ([]launcher.WishLinkRole, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.current(ctx, id); err != nil {
		return nil, tajiduoFailure(err)
	}
	link := b.sessions[id]
	if link == nil || link.committed {
		saved, err := b.savedLinkLocked(ctx, id)
		if err != nil {
			return nil, tajiduoFailure(err)
		}
		link = saved
	}
	if link.busy {
		return nil, tajiduoFailure(tajiduo.ErrInvalidInput)
	}
	link.busy = !link.committed
	defer func() { link.busy = false }()
	ctx, cancel := link.request(ctx)
	defer cancel()
	b.mu.Unlock()
	list, err := tajiduo.DoRead(ctx, link.session, b.client.Roles)
	b.mu.Lock()
	if b.sessions[id] != link || b.current(ctx, id) != nil {
		return nil, context.Canceled
	}
	if err != nil {
		return nil, tajiduoFailure(err)
	}
	roles := make([]launcher.WishLinkRole, 0, len(list.Roles))
	for _, role := range list.Roles {
		roles = append(roles, launcher.WishLinkRole{ID: role.ID, Name: role.Name, Bound: role.ID == list.BoundRoleID})
	}
	link.roles = roles
	return append([]launcher.WishLinkRole(nil), roles...), nil
}
func (b *TajiduoBackend) Bind(ctx context.Context, id, role string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.current(ctx, id); err != nil {
		return tajiduoFailure(err)
	}
	link := b.sessions[id]
	if link == nil || link.committed || link.busy {
		return tajiduoFailure(tajiduo.ErrInvalidInput)
	}
	found := false
	for _, r := range link.roles {
		if r.ID == role {
			found = true
		}
	}
	if !found {
		return tajiduoFailure(tajiduo.ErrInvalidInput)
	}
	link.busy = true
	defer func() { link.busy = false }()
	ctx, cancel := link.request(ctx)
	defer cancel()
	b.mu.Unlock()
	access, err := link.session.Access(ctx)
	if err == nil {
		err = b.client.BindRole(ctx, access, role)
		if errors.Is(err, tajiduo.ErrAuthExpired) {
			link.session.InvalidateAccess(access.Token)
		}
	}
	b.mu.Lock()
	if b.sessions[id] != link || b.current(ctx, id) != nil {
		return context.Canceled
	}
	if err != nil {
		return tajiduoFailure(err)
	}
	for i := range link.roles {
		link.roles[i].Bound = link.roles[i].ID == role
	}
	return nil
}
func (b *TajiduoBackend) Complete(ctx context.Context, id, role string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.current(ctx, id); err != nil {
		return tajiduoFailure(err)
	}
	link := b.sessions[id]
	if link == nil || link.committed || link.busy {
		return tajiduoFailure(tajiduo.ErrInvalidInput)
	}
	bound := false
	for _, r := range link.roles {
		if r.ID == role && r.Bound {
			bound = true
		}
	}
	if !bound {
		return tajiduoFailure(tajiduo.ErrNoBoundRole)
	}
	g := link.session.Grant()
	g.RoleID = role
	if err := b.accounts.LinkTajiduo(id, toAccountGrant(g)); err != nil {
		return tajiduoFailure(err)
	}
	initial := link.session.CachedAccess()
	initial.RoleID = role
	b.installLocked(id, g, initial, true)
	b.mu.Unlock()
	b.reconcileKeepalive()
	b.mu.Lock()
	return nil
}
func (b *TajiduoBackend) Cancel(ctx context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.generation++
	if link := b.sessions[id]; link != nil && !link.committed {
		b.discardLocked(id)
	}
	return nil
}
func (b *TajiduoBackend) Unlink(ctx context.Context, id string) error {
	b.mu.Lock()
	if err := b.current(ctx, id); err != nil {
		b.mu.Unlock()
		return tajiduoFailure(err)
	}
	if err := b.accounts.UnlinkTajiduo(id); err != nil {
		b.mu.Unlock()
		return tajiduoFailure(err)
	}
	b.generation++
	b.discardLocked(id)
	b.mu.Unlock()
	b.clearSessionPrefs(ctx, id)
	b.reconcileKeepalive()
	return nil
}
func (b *TajiduoBackend) Fetch(ctx context.Context, id, role string) (launcher.WishImportReport, error) {
	link, err := b.savedLink(ctx, id)
	if err != nil {
		return launcher.WishImportReport{}, tajiduoFailure(err)
	}
	ctx, cancel := link.request(ctx)
	defer cancel()
	if role == "" || role != link.session.Grant().RoleID {
		return launcher.WishImportReport{}, launcher.WishLinkError{Kind: state.WishLinkRoleMismatch}
	}
	snapshot, err := tajiduo.DoRead(ctx, link.session, b.client.Gacha)
	if err != nil {
		return launcher.WishImportReport{}, tajiduoFailure(err)
	}
	if b.archives == nil {
		return launcher.WishImportReport{}, tajiduoFailure(tajiduo.ErrInvalidInput)
	}
	report, err := b.archives.MergeSnapshot(ctx, snapshot)
	if err != nil {
		return report, tajiduoFailure(err)
	}
	// Official names are a display supplement fetched after the records already
	// merged. A failure here must not fail the fetch or hide merged records.
	if catalog, catalogErr := tajiduo.DoRead(ctx, link.session, b.client.Characters); catalogErr == nil && len(catalog.Items) > 0 {
		_ = b.archives.SaveCatalog(ctx, gacha.Catalog{FetchedAt: catalog.FetchedAt, Items: catalog.Items})
	}
	return report, nil
}
