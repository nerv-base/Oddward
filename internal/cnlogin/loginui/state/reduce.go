// SPDX-License-Identifier: GPL-3.0-or-later

package state

import (
	"strings"

	"github.com/nerv-base/Oddward/internal/cnlogin/loginui"
)

// CredentialPaste 去掉整行复制附带的换行，保留密码中的空格。多行或超长内容不插入。
func CredentialPaste(current string, sel Selection, text string) string {
	line := strings.Trim(text, "\r\n")
	if len(line) > loginui.MaxCredentialBytes || strings.ContainsAny(line, "\r\n") {
		return ""
	}
	chars := []rune(current)
	if sel.Start < 0 || sel.End < sel.Start || sel.End > len(chars) {
		return ""
	}
	if len(current)-len(string(chars[sel.Start:sel.End]))+len(line) > loginui.MaxCredentialBytes {
		return ""
	}
	return line
}

// Reduce applies ev to s and returns the next state and emitted side effects.
func Reduce(s State, ev Event) (State, []Effect) {
	switch ev.Kind {
	case EvSnapshot:
		return applySnapshot(s, ev.Model)
	case EvSelectTab:
		if !s.CanAct() || s.Model.Screen != "phone" {
			return s, nil
		}
		if ev.Tab == TabPassword && !s.Model.CanPassword {
			return s, nil
		}
		if ev.Tab != TabSMS && ev.Tab != TabPassword {
			return s, nil
		}
		if s.Form.Tab == ev.Tab {
			return s, nil
		}
		if ev.Tab == TabPassword && s.Form.Account == "" && s.Form.Phone != "" {
			s.Form.Account = s.Form.Phone
		}
		if ev.Tab == TabSMS && s.Form.Phone == "" && isPhonePrefix(s.Form.Account) {
			s.Form.Phone = s.Form.Account
		}
		s.Form.Tab = ev.Tab
		s.Form.PasswordVisible = false
		s.Form.Focused = FocusNone
		return s, nil
	case EvSetPhone:
		s.Form.Phone = ev.Text
		return s, nil
	case EvSetCaptcha:
		s.Form.Captcha = ev.Text
		return s, nil
	case EvSetAccount:
		s.Form.Account = ev.Text
		return s, nil
	case EvSetPassword:
		s.Form.Password = ev.Text
		return s, nil
	case EvTogglePasswordVisible:
		if !s.CanAct() || s.Model.Screen != "phone" || s.Form.Tab != TabPassword {
			return s, nil
		}
		s.Form.PasswordVisible = !s.Form.PasswordVisible
		return s, nil
	case EvSetRemember:
		s.Form.Remember = ev.Bool
		return s, nil
	case EvSetRenameDraft:
		s.Form.RenameDraft = ev.Text
		return s, nil
	case EvFocusChanged:
		s.Form.Focused = ev.Focus
		return s, nil
	case EvSelectionChanged:
		switch ev.Focus {
		case FocusPhone:
			s.Form.PhoneSel = ev.Selection
		case FocusCaptcha:
			s.Form.CaptchaSel = ev.Selection
		case FocusAccount:
			s.Form.AccountSel = ev.Selection
		case FocusPassword:
			s.Form.PasswordSel = ev.Selection
		case FocusRename:
			s.Form.RenameSel = ev.Selection
		}
		return s, nil
	case EvScrollChanged:
		if ev.SetFormScroll {
			s.Form.FormScroll = ev.FormScroll
		}
		if ev.SetAccScroll {
			s.Form.AccountsScroll = ev.AccountsScroll
		}
		return s, nil
	case EvConsumeRestore:
		s.RestoreFocus = FocusNone
		s.RestoreSelection = false
		return s, nil
	case EvClickPrimary:
		return clickPrimary(s)
	case EvClickSendSMS:
		if !s.CanSendSMS() {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "send_sms", Phone: s.Form.Phone})
	case EvClickOtherAccount:
		if !s.CanAct() || s.Model.Screen != "accounts" {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "other_account"})
	case EvClickOfficial:
		if !s.CanAct() || !s.Model.CanOfficial {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "official"})
	case EvClickHelp:
		if !s.CanAct() || !s.ShowHelp() {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "help"})
	case EvClickBack:
		if !s.CanAct() || !s.Model.CanBack {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "back"})
	case EvClickClose:
		if !s.ShowClose() {
			return s, nil
		}
		return s, []Effect{{Kind: EffectRequestClose}}
	case EvSelectAccount:
		if !s.CanAct() || s.Model.Screen != "accounts" || s.Form.EditMode != EditNone {
			return s, nil
		}
		if ev.AccountID == "" || ev.AccountID == s.Model.SelectedAccountID || !hasAccount(s.Model.Accounts, ev.AccountID) {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "select_account", AccountID: ev.AccountID})
	case EvBeginRename:
		if !s.CanAct() || s.Model.Screen != "accounts" {
			return s, nil
		}
		sel := s.SelectedAccount()
		if sel == nil {
			return s, nil
		}
		s.Form.EditMode = EditRename
		s.Form.EditAccountID = sel.ID
		s.Form.RenameDraft = sel.Label
		s.Form.RenameSel = Selection{Start: 0, End: len([]rune(sel.Label))}
		s.Form.Focused = FocusRename
		s.RestoreFocus = FocusRename
		s.RestoreSelection = true
		return s, nil
	case EvBeginDelete:
		if !s.CanAct() || s.Model.Screen != "accounts" {
			return s, nil
		}
		sel := s.SelectedAccount()
		if sel == nil {
			return s, nil
		}
		s.Form.EditMode = EditDelete
		s.Form.EditAccountID = sel.ID
		s.Form.RenameDraft = ""
		return s, nil
	case EvCancelEdit:
		if s.Form.EditMode == EditNone {
			return s, nil
		}
		s.Form.EditMode = EditNone
		s.Form.EditAccountID = ""
		s.Form.RenameDraft = ""
		s.Form.RenameSel = Selection{}
		s.Form.Focused = FocusNone
		return s, nil
	case EvConfirmRename:
		if !s.CanAct() || s.Form.EditMode != EditRename || s.Form.EditAccountID == "" {
			return s, nil
		}
		return emitIntent(s, loginui.Event{
			Kind:      "rename_account",
			AccountID: s.Form.EditAccountID,
			Label:     s.Form.RenameDraft,
		})
	case EvConfirmDelete:
		if !s.CanAct() || s.Form.EditMode != EditDelete || s.Form.EditAccountID == "" {
			return s, nil
		}
		return emitIntent(s, loginui.Event{
			Kind:      "delete_account",
			AccountID: s.Form.EditAccountID,
		})
	case EvPressEnter:
		switch s.Form.EditMode {
		case EditRename:
			return Reduce(s, Event{Kind: EvConfirmRename})
		case EditDelete:
			return Reduce(s, Event{Kind: EvConfirmDelete})
		default:
			return clickPrimary(s)
		}
	case EvPressEscape:
		if s.Form.EditMode != EditNone {
			return Reduce(s, Event{Kind: EvCancelEdit})
		}
		if s.ShowClose() {
			return s, []Effect{{Kind: EffectRequestClose}}
		}
		return s, nil
	default:
		return s, nil
	}
}

func applySnapshot(s State, m loginui.Model) (State, []Effect) {
	phone := s.smsPhone
	if !m.Busy || m.Screen != "phone" {
		s.smsPhone = ""
	}
	if m.Screen == "welcome" {
		s.HasModel = true
		s.Model = m
		s.Form.Screen = m.Screen
		s.Form.Pending = false
		s.Form.Phone = ""
		s.Form.Captcha = ""
		s.Form.Account = ""
		s.Form.Password = ""
		s.Form.PasswordVisible = false
		s.Form.EditMode = EditNone
		s.Form.EditAccountID = ""
		s.Form.RenameDraft = ""
		return s, []Effect{{Kind: EffectEnterBanner}}
	}
	screenChanged := !s.HasModel || s.Model.Screen != m.Screen
	if screenChanged || m.SwitchToSMS {
		s.Form = FormState{
			Screen:   m.Screen,
			Remember: m.Remember,
		}
		if m.SwitchToSMS {
			// 新建短信表单，避免沿用原先为其他号码输入的验证码。
			s.Form.Tab = TabSMS
			s.Form.Phone = phone
		}
		s.FormGen++
		s.RestoreFocus = FocusNone
		s.RestoreSelection = false
	} else {
		// Same-screen updates (such as 1-second SMS countdown ticks) preserve
		// unsubmitted phone, captcha, remember, selection, focus and scroll.
		s.Form.Screen = m.Screen
		s.Form.Pending = false
		if !m.CanPassword && s.Form.Tab == TabPassword {
			s.Form.Tab = TabSMS
			s.Form.PasswordVisible = false
		}
		s.Form.EditMode = EditNone
		s.Form.EditAccountID = ""
		s.Form.RenameDraft = ""
		s.Form.RenameSel = Selection{}
	}
	s.HasModel = true
	s.Model = m
	return s, nil
}

func clickPrimary(s State) (State, []Effect) {
	if !s.CanPrimary() {
		return s, nil
	}
	switch s.Model.Screen {
	case "notice":
		return emitIntent(s, loginui.Event{Kind: "acknowledge"})
	case "phone":
		if s.Form.Tab == TabPassword && s.Model.CanPassword {
			ev := loginui.Event{
				Kind:     "login_password",
				Account:  s.Form.Account,
				Password: s.Form.Password,
				Remember: s.Form.Remember,
			}
			account := strings.TrimSpace(ev.Account)
			if len(account) == 11 && account[0] == '1' && isPhonePrefix(account) {
				s.smsPhone = account
			}
			// Immediately wipe unsubmitted account/password from memory and bump
			// FormGen so text editors discard any undo history of the password.
			s.Form.Account = ""
			s.Form.Password = ""
			s.Form.PasswordVisible = false
			s.Form.AccountSel = Selection{}
			s.Form.PasswordSel = Selection{}
			s.FormGen++
			return emitIntent(s, ev)
		}
		ev := loginui.Event{
			Kind:     "login_phone",
			Phone:    s.Form.Phone,
			Captcha:  s.Form.Captcha,
			Remember: s.Form.Remember,
		}
		// Immediately wipe unsubmitted phone/captcha from memory and bump
		// FormGen so text editors discard any undo history of the captcha.
		s.Form.Phone = ""
		s.Form.Captcha = ""
		s.Form.PhoneSel = Selection{}
		s.Form.CaptchaSel = Selection{}
		s.FormGen++
		return emitIntent(s, ev)
	case "accounts":
		sel := s.SelectedAccount()
		if sel == nil {
			return s, nil
		}
		return emitIntent(s, loginui.Event{Kind: "login_saved", AccountID: sel.ID})
	default:
		return s, nil
	}
}

func emitIntent(s State, ev loginui.Event) (State, []Effect) {
	s.Form.Pending = true
	return s, []Effect{{Kind: EffectEmitEvent, Event: ev}}
}

func hasAccount(accounts []loginui.Account, id string) bool {
	for _, a := range accounts {
		if a.ID == id {
			return true
		}
	}
	return false
}

func isPhonePrefix(s string) bool {
	if s == "" || len(s) > 11 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
