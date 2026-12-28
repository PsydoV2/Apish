package tui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
)

type authKind int

const (
	authNone   authKind = iota
	authBearer          // Authorization: Bearer <token>
	authBasic           // Authorization: Basic base64(user:pass)
	authAPIKey          // <header name>: <value>
)

var (
	authLabels = []string{"None", "Bearer", "Basic", "API Key"}
	authNames  = []string{"", "bearer", "basic", "apikey"} // used in collections.json
)

// authForm edits the authentication. focused is -1 on the type selector and
// otherwise the index into inputs.
type authForm struct {
	kind    authKind
	focused int
	token   textinput.Model
	user    textinput.Model
	pass    textinput.Model
	keyName textinput.Model
	keyVal  textinput.Model
}

func newAuthForm() authForm {
	secret := func(placeholder string, width int) textinput.Model {
		in := newInput(placeholder, width)
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = '•'
		return in
	}
	return authForm{
		focused: -1,
		token:   secret("eyJhbGci...  or {{token}}", 50),
		user:    newInput("username", 30),
		pass:    secret("password", 30),
		keyName: newInput("X-API-Key", 22),
		keyVal:  secret("sk-...", 30),
	}
}

// inputs returns the fields of the selected type.
func (a *authForm) inputs() []*textinput.Model {
	switch a.kind {
	case authBearer:
		return []*textinput.Model{&a.token}
	case authBasic:
		return []*textinput.Model{&a.user, &a.pass}
	case authAPIKey:
		return []*textinput.Model{&a.keyName, &a.keyVal}
	}
	return nil
}

// focus moves the focus to input i, or to the type selector if i is -1.
func (a authForm) focus(i int) (authForm, tea.Cmd) {
	a.focused = i
	var cmd tea.Cmd
	for j, in := range a.inputs() {
		if j == i {
			cmd = in.Focus()
		} else {
			in.Blur()
		}
	}
	return a, cmd
}

func (a authForm) selectKind(k authKind) authForm {
	a, _ = a.focus(-1)
	a.kind = k
	return a
}

// update handles a message; see kvEditor.update for handled.
func (a authForm) update(msg tea.Msg) (form authForm, cmd tea.Cmd, handled bool) {
	n := len(a.inputs())
	key, isKey := msg.(tea.KeyMsg)
	if isKey {
		switch s := key.String(); s {
		case "tab", "enter":
			if a.focused+1 < n {
				a, cmd = a.focus(a.focused + 1)
				return a, cmd, true
			}
			a, _ = a.focus(-1)
			return a, nil, false
		case "shift+tab":
			if a.focused >= 0 {
				a, cmd = a.focus(a.focused - 1)
				return a, cmd, true
			}
			return a, nil, false
		case "esc":
			if a.focused >= 0 {
				a, _ = a.focus(-1)
				return a, nil, true
			}
			return a, nil, false
		case "1", "2", "3", "4":
			// Only a shortcut on the selector: in a field, digits are text.
			if a.focused < 0 {
				a = a.selectKind(authKind(s[0] - '1'))
				if len(a.inputs()) > 0 {
					a, cmd = a.focus(0)
				}
				return a, cmd, true
			}
		case "left", "right":
			if a.focused < 0 {
				step := 1
				if s == "left" {
					step = len(authLabels) - 1
				}
				return a.selectKind((a.kind + authKind(step)) % authKind(len(authLabels))), nil, true
			}
		}
	}
	if a.focused < 0 || a.focused >= n {
		return a, nil, false
	}
	in := a.inputs()[a.focused]
	*in, cmd = in.Update(msg)
	return a, cmd, true
}

func (a authForm) spec() authSpec {
	switch a.kind {
	case authBearer:
		return authSpec{kind: a.kind, secret: a.token.Value()}
	case authBasic:
		return authSpec{kind: a.kind, name: a.user.Value(), secret: a.pass.Value()}
	case authAPIKey:
		return authSpec{kind: a.kind, name: a.keyName.Value(), secret: a.keyVal.Value()}
	}
	return authSpec{}
}

func (a authForm) withSpec(s authSpec) authForm {
	a = a.selectKind(s.kind)
	switch s.kind {
	case authBearer:
		a.token.SetValue(s.secret)
	case authBasic:
		a.user.SetValue(s.name)
		a.pass.SetValue(s.secret)
	case authAPIKey:
		a.keyName.SetValue(s.name)
		a.keyVal.SetValue(s.secret)
	}
	return a
}

var varRef = regexp.MustCompile(`^\{\{[^{}]+\}\}$`)

// toConfig converts s for saving. Literal secrets are left out; dropped reports that.
func (s authSpec) toConfig() (auth *config.Auth, dropped bool) {
	if s.kind == authNone {
		return nil, false
	}
	auth = &config.Auth{Kind: authNames[s.kind], Name: s.name}
	if varRef.MatchString(s.secret) {
		auth.Secret = s.secret
	}
	return auth, auth.Secret != s.secret
}

func authFromConfig(a *config.Auth) authSpec {
	if a != nil {
		for i, name := range authNames {
			if i > 0 && name == a.Kind {
				return authSpec{kind: authKind(i), name: a.Name, secret: a.Secret}
			}
		}
	}
	return authSpec{}
}

func (a authForm) summary() string {
	if a.kind == authAPIKey && a.keyName.Value() != "" {
		return truncate(a.keyName.Value(), 40)
	}
	return authLabels[a.kind]
}

func (a authForm) hints() []hint {
	if a.focused < 0 {
		return []hint{{"1–4 ←/→", "auth type"}}
	}
	return nil
}

func (a authForm) rows() []string {
	const pad = "     "
	badges := make([]string, len(authLabels))
	for i, label := range authLabels {
		style := idleBadgeStyle
		if authKind(i) == a.kind {
			style = authActiveBadgeStyle
		}
		badges[i] = style.Render(label) + " "
	}
	mark := pad
	if a.focused < 0 {
		mark = cursorStyle.Render("   > ")
	}
	rows := []string{mark + strings.Join(badges, ""), ""}

	field := func(label string, in textinput.Model) {
		rows = append(rows, pad+" "+labelStyle.Width(14).Render(label)+in.View())
	}
	switch a.kind {
	case authBearer:
		field("Token", a.token)
	case authBasic:
		field("Username", a.user)
		rows = append(rows, "")
		field("Password", a.pass)
	case authAPIKey:
		field("Header name", a.keyName)
		rows = append(rows, "")
		field("Value", a.keyVal)
	default:
		rows = append(rows, pad+" "+subtitleStyle.Render("No authentication"))
	}
	return rows
}
