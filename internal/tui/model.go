// Package tui implements the terminal user interface.
//
// Every screen has its own file with an update function and a view function.
package tui

import (
	"context"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/PsydoV2/Apish/internal/config"
	"github.com/PsydoV2/Apish/internal/httpclient"
)

type view int

const (
	menuView view = iota
	requestView
	saveView
	historyView
	responseView
	pickView
	collectionsView
	webhookSetupView
	webhookLiveView
	settingsView
	envListView
	envEditView
)

type field int

const (
	fieldURL field = iota
	fieldParams
	fieldHeaders
	fieldAuth
	fieldBody
	fieldCaptures
)

var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

func hasBody(method string) bool {
	return method == "POST" || method == "PUT" || method == "PATCH" || method == "DELETE"
}

// Model is the state of the whole application.
type Model struct {
	version    string
	activeView view
	width      int
	height     int
	notice     notice
	confirm    string // action that the next key press has to repeat
	confirmed  string // the same, for the key being handled

	// Only set while rendering, see layout.go
	inSplit   bool
	unfocused bool
	natural   bool

	menuCursor int

	// Persisted data
	settings    config.Settings
	history     config.History
	envs        config.Environments
	collections config.Collections
	project     config.Project
	sessionVars map[string]string // captured while no environment was active

	// Request form
	origin      view // where Esc leads to
	methodIdx   int
	activeField field
	urlInput    textinput.Model
	params      kvEditor
	headers     kvEditor
	auth        authForm
	bodyMode    bodyMode
	bodyKV      kvEditor
	bodyInput   textarea.Model
	bodySource  string              // exact text put into bodyInput, which normalizes it ...
	bodyShown   string              // ... to this
	historyIdx  int                 // -1 = not browsing
	draft       config.HistoryEntry // the form before browsing the history
	captures    kvEditor
	saved       savedRef // the loaded saved request

	// Save prompt
	saveInput     textinput.Model
	saveToProject bool

	collCursor int

	// History list
	histFilter textinput.Model
	histCursor int
	listOrigin view // where Esc leads to from the history and environments

	// Request in flight, or the last one sent
	loading   bool
	reqID     int
	cancel    context.CancelFunc
	sent      httpclient.Request
	sentEntry config.HistoryEntry

	response responsePane
	pick     pickState
	hook     hookState

	settingsCursor int

	// Environment editor
	envCursor    int
	envEditIdx   int
	envNameInput textinput.Model
	envOnName    bool
	envVars      kvEditor
}

// New creates the model from the loaded state. A loadErr is shown to the user.
func New(state config.State, loadErr error, version string) Model {
	applyTheme(state.Settings.Theme)

	body := textarea.New()
	body.Placeholder = "{\n  \"key\": \"value\"\n}"
	body.ShowLineNumbers = false
	body.MaxHeight = 0 // the default limits the number of lines
	body.SetWidth(60)
	body.SetHeight(8)

	m := Model{
		version:      version,
		settings:     state.Settings,
		history:      state.History,
		envs:         state.Envs,
		collections:  state.Collections,
		project:      state.Project,
		historyIdx:   -1,
		urlInput:     newInput("https://api.example.com/users  (or paste curl ...)", 60),
		params:       newKVEditor("PARAM", "VALUE", "param"),
		headers:      newKVEditor("HEADER", "VALUE", "Header-Name"),
		auth:         newAuthForm(),
		bodyKV:       newKVEditor("KEY", "VALUE", "key"),
		bodyInput:    body,
		captures:     newKVEditor("VARIABLE", "FROM RESPONSE", "token"),
		pick:         newPickState(),
		saveInput:    newInput("collection/name", 50),
		histFilter:   newInput("filter by method, URL or status", 50),
		response:     newResponsePane(),
		hook:         newHookState(),
		envNameInput: newInput("environment-name", 40),
		envVars:      newKVEditor("VARIABLE", "VALUE", "variable"),
	}
	if loadErr != nil {
		m = m.withError(loadErr)
	}
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

func (m Model) withError(err error) Model {
	m.notice = notice{text: err.Error(), isErr: true}
	return m
}

func (m Model) withInfo(text string) Model {
	m.notice = notice{text: text}
	return m
}

// ask requires pressing the same key twice for an action. ok is true if this is
// the second time in a row; otherwise the question is shown.
func (m Model) ask(action, question string) (_ Model, ok bool) {
	if m.confirmed == action {
		return m, true
	}
	m.confirm = action
	m.notice = notice{text: question, isErr: true}
	return m, false
}
