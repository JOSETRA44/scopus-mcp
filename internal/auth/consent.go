package auth

import (
	"html/template"
	"net/http"
)

type consentData struct {
	Request      string
	ClientName   string
	RedirectHost string
	Error        string
}

// The consent page collects the user's own Elsevier key. It loads nothing
// external, cannot be framed, and posts back only to this server.
var consentTmpl = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Connect Scopus</title>
<style>
:root{--bg:#f6f7f9;--card:#fff;--fg:#1b1f24;--muted:#5b6470;--accent:#e9711c;--err:#b42318;--border:#d7dce2}
@media (prefers-color-scheme:dark){:root{--bg:#0f1115;--card:#171a21;--fg:#e8eaed;--muted:#9aa3ad;--border:#2a2f38}}
*{box-sizing:border-box}body{margin:0;font:16px/1.5 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;background:var(--bg);color:var(--fg)}
main{max-width:460px;margin:6vh auto;padding:0 16px}
.card{background:var(--card);border:1px solid var(--border);border-radius:14px;padding:28px}
h1{font-size:1.35rem;margin:0 0 6px}p{margin:.4rem 0;color:var(--muted)}
label{display:block;font-weight:600;margin:18px 0 6px}
input{width:100%;padding:11px 12px;border:1px solid var(--border);border-radius:9px;background:transparent;color:var(--fg);font:inherit}
input:focus{outline:2px solid var(--accent);outline-offset:1px}
.row{display:flex;gap:10px;margin-top:22px}
button{flex:1;padding:11px;border-radius:9px;border:1px solid var(--border);font:inherit;font-weight:600;cursor:pointer;background:transparent;color:var(--fg)}
button.primary{background:var(--accent);border-color:var(--accent);color:#fff}
.err{color:var(--err);border:1px solid var(--err);border-radius:9px;padding:10px 12px;margin-top:14px}
small{color:var(--muted)}a{color:var(--accent)}
</style></head><body><main><div class="card">
<h1>Connect your Scopus account</h1>
<p><strong>{{if .ClientName}}{{.ClientName}}{{else}}An MCP client{{end}}</strong> wants to search Scopus on your behalf{{if .RedirectHost}} and will return to <strong>{{.RedirectHost}}</strong>{{end}}.</p>
<p>Use your own Elsevier API key. Requests run with your key and count against your own quota. This server does not store your key; it is encrypted inside the access token given to your client.</p>
{{if .Error}}<div class="err" role="alert">{{.Error}}</div>{{end}}
<form method="post" action="/oauth/authorize" autocomplete="off">
<input type="hidden" name="request" value="{{.Request}}">
<label for="api_key">Elsevier API key</label>
<input id="api_key" name="api_key" type="password" required maxlength="256" spellcheck="false">
<small>Get one at <a href="https://dev.elsevier.com/" target="_blank" rel="noopener noreferrer">dev.elsevier.com</a>.</small>
<label for="inst_token">Institutional token <small>(optional)</small></label>
<input id="inst_token" name="inst_token" type="password" maxlength="256" spellcheck="false">
<div class="row"><button type="submit" name="action" value="deny" formnovalidate>Cancel</button>
<button class="primary" type="submit" name="action" value="allow">Connect</button></div>
</form></div></main></body></html>`))

var errorTmpl = template.Must(template.New("error").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Authorization error</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:460px;margin:8vh auto;padding:0 16px}</style></head>
<body><h1>Authorization error</h1><p>{{.}}</p></body></html>`))

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
}

func renderConsent(w http.ResponseWriter, d consentData) {
	securityHeaders(w)
	if d.Error != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = consentTmpl.Execute(w, d)
}

func renderError(w http.ResponseWriter, status int, msg string) {
	securityHeaders(w)
	w.WriteHeader(status)
	_ = errorTmpl.Execute(w, msg)
}
