package servicios

import (
	"fmt"
	"sort"
	"strings"
)

const (
	TransporteMCP     = "mcp"
	TransporteDirecto = "directo"
)

type App struct {
	Slug       string
	Nombre     string
	Transporte string
	Endpoint   string
	Scopes     []string
	Motivo     string
	Autorizar  string
	Token      string
	Revocar    string
}

func (a App) Valido() error {
	if a.Slug == "" {
		return fmt.Errorf("la app no tiene slug")
	}
	if a.Nombre == "" {
		return fmt.Errorf("%s no tiene nombre", a.Slug)
	}
	switch a.Transporte {
	case TransporteMCP:
		if a.Endpoint == "" {
			return fmt.Errorf("%s es mcp y no tiene endpoint", a.Slug)
		}
	case TransporteDirecto:
		if a.Autorizar == "" || a.Token == "" {
			return fmt.Errorf("%s es directo y le faltan autorizar/token", a.Slug)
		}
		if a.Endpoint == "" {
			return fmt.Errorf("%s es directo y no tiene endpoint", a.Slug)
		}
	default:
		return fmt.Errorf("%s tiene transporte %q, que no existe", a.Slug, a.Transporte)
	}
	return nil
}

var Catalogo = []App{
	{Slug: "gmail", Nombre: "Gmail", Transporte: TransporteDirecto,
		Endpoint:  "https://gmail.googleapis.com/gmail/v1",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes: []string{
			"https://www.googleapis.com/auth/gmail.modify",
			"https://www.googleapis.com/auth/gmail.send",
		}},
	{Slug: "notion", Nombre: "Notion", Transporte: TransporteMCP,
		Endpoint: "https://mcp.notion.com/mcp",
		Scopes:   []string{"default"}},
	{Slug: "linear", Nombre: "Linear", Transporte: TransporteMCP,
		Endpoint: "https://mcp.linear.app/mcp"},
	{Slug: "slack", Nombre: "Slack", Transporte: TransporteMCP,
		Endpoint: "https://mcp.slack.com/mcp",
		Motivo:   "hace falta crear la app de Slack y pegar sus credenciales en el servidor"},

	{Slug: "googlesheets", Nombre: "Google Sheets", Transporte: TransporteDirecto,
		Endpoint:  "https://sheets.googleapis.com/v4",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/spreadsheets"}},
	{Slug: "googledocs", Nombre: "Google Docs", Transporte: TransporteDirecto,
		Endpoint:  "https://docs.googleapis.com/v1",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/documents"}},
	{Slug: "googletasks", Nombre: "Google Tasks", Transporte: TransporteDirecto,
		Endpoint:  "https://tasks.googleapis.com/tasks/v1",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/tasks"}},
	{Slug: "googlecalendar", Nombre: "Google Calendar", Transporte: TransporteDirecto,
		Endpoint:  "https://www.googleapis.com/calendar/v3",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/calendar"}},
	{Slug: "googledrive", Nombre: "Google Drive", Transporte: TransporteDirecto,
		Endpoint:  "https://www.googleapis.com/drive/v3",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/drive.file"}},
	{Slug: "googleclassroom", Nombre: "Google Classroom", Transporte: TransporteDirecto,
		Endpoint:  "https://classroom.googleapis.com/v1",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes: []string{
			"https://www.googleapis.com/auth/classroom.courses.readonly",
			"https://www.googleapis.com/auth/classroom.rosters.readonly",
			"https://www.googleapis.com/auth/classroom.profile.emails",
			"https://www.googleapis.com/auth/classroom.announcements.readonly",
			"https://www.googleapis.com/auth/classroom.coursework.me.readonly",
			"https://www.googleapis.com/auth/classroom.coursework.students.readonly",
			"https://www.googleapis.com/auth/classroom.student-submissions.me.readonly",
		}},
}

func AppPorSlug(slug string) (App, bool) {
	slug = strings.TrimSpace(strings.ToLower(slug))
	for _, a := range Catalogo {
		if a.Slug == slug {
			return a, true
		}
	}
	return App{}, false
}

func SlugsDelCatalogo() []string {
	out := make([]string, 0, len(Catalogo))
	for _, a := range Catalogo {
		out = append(out, a.Slug)
	}
	sort.Strings(out)
	return out
}
