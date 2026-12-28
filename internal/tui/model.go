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
	responseView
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
	deleting   bool // the next "d" deletes, any other key cancels

	menuCursor int

	// Persisted data
	settings    config.Settings
	history     config.History
	envs        config.Environments
	collections config.Collections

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
	bodySource  string // exact text put into bodyInput, which normalizes it ...
	bodyShown   string // ... to this
	historyIdx  int    // -1 = not browsing
	savedPath   string // path of the loaded saved request

	// Save prompt
	saveInput     textinput.Model
	saveOverwrite string // path confirmed to be overwritten

	collCursor int

	// Request in flight, or the last one sent
	loading bool
	reqID   int
	cancel  context.CancelFunc
	sent    httpclient.Request

	response responsePane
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
		historyIdx:   -1,
		urlInput:     newInput("https://api.example.com/users  (or paste curl ...)", 60),
		params:       newKVEditor("PARAM", "VALUE", "param"),
		headers:      newKVEditor("HEADER", "VALUE", "Header-Name"),
		auth:         newAuthForm(),
		bodyKV:       newKVEditor("KEY", "VALUE", "key"),
		bodyInput:    body,
		saveInput:    newInput("collection/name", 50),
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

// confirmDelete asks to press the key again; ok is true on the second press.
func (m Model) confirmDelete(name string) (_ Model, ok bool) {
	if m.deleting {
		m.deleting = false
		return m, true
	}
	m.deleting = true
	m.notice = notice{text: "press d again to delete " + name, isErr: true}
	return m, false
}
