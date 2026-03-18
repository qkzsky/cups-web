package server

import (
	"html/template"
	"io/fs"
	"net/http"
)

var indexTmpl *template.Template

func initTemplates() error {
	sub, err := fs.Sub(embeddedFS, "templates")
	if err != nil {
		return err
	}
	indexTmpl, err = template.ParseFS(sub, "index.html")
	return err
}

func renderIndex(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return indexTmpl.Execute(w, nil)
}