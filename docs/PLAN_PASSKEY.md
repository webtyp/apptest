> Lee `AGENTS.md` en la raíz del repo antes de cualquier cambio.
> Termina por tu cuenta: cuando `gotest` pase y la documentación esté al día, haz commit, push y abre el PR sin preguntar. Si te bloqueas 30 minutos, abre el PR indicando qué falla.

# Plan: `Session.EnablePasskey()` con autenticador virtual CDP WebAuthn (D3-B, D8)

## Herramientas
```bash
go install webtyp.com/devflow/cmd/gotest@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

## Búsqueda en el ecosistema
- `ls ~/Dev/Project/webtyp/devbrowser/cdproto/webauthn`: `webtyp/devbrowser/cdproto/webauthn/webauthn.go` ya está vendored con `Enable`, `AddVirtualAuthenticator`, `VirtualAuthenticatorOptions`, `SetUserVerified`, `SetAutomaticPresenceSimulation`. `apptest/session.go:11` ya importa `webtyp.com/devbrowser/cdproto/runtime`.
- Decisión: **reutilizar** `devbrowser/cdproto/webauthn` desde `apptest/session.go` mediante un método explícito `EnablePasskey() *Session`.

## Puerta de diseño API (`api-design`)
1. **Arte previo:**
   - Chrome DevTools Protocol `WebAuthn`: <https://chromedevtools.github.io/devtools-protocol/tot/WebAuthn/>
   - Chrome DevTools WebAuthn guide: <https://developer.chrome.com/docs/devtools/webauthn>
   - Playwright `CDPSession`: <https://playwright.dev/docs/api/class-cdpsession>
   Todos usan el mismo dominio CDP `WebAuthn.enable` + `WebAuthn.addVirtualAuthenticator` con protocolo `ctap2`, transporte `internal`, `hasResidentKey: true`, `hasUserVerification: true`, `isUserVerified: true`, `automaticPresenceSimulation: true`.
2. **Prueba del nombre para novatos:** `ses.EnablePasskey() *Session` — verbo + objeto en 2 palabras, consistente con `OpenHome()`, `OpenScreen()`.
3. **Libro de complejidad:**
   - Conceptos nuevos: +1 (`EnablePasskey`) / −0
   - Archivos a tocar: +1 (`session.go`) / −0
   - Líneas en consumidor: +1 (`ses.EnablePasskey()`) / −0
   - Formas de hacer lo mismo: +0 / −0
4. **Dónde pertenece:** en `webtyp/apptest` (`Session`), porque cada `Session` es un `BrowserContext` aislado (`chromedp.WithNewBrowserContext()`, `session.go:55`).
5. **Qué borra este cambio:** capacidad nueva que desbloquea pruebas reales de passkey sin saltar la UI.

## APIs usadas
- `webauthn.Enable().Do(ctx)` (`webtyp/devbrowser/cdproto/webauthn/webauthn.go:30`)
- `webauthn.AddVirtualAuthenticator(&webauthn.VirtualAuthenticatorOptions{...}).Do(ctx)` (`webauthn.go:75`)

## Etapas

### Etapa 1 — `Session.EnablePasskey()`
Archivo: `session.go`.
Agregar `passkeyAuthID webauthn.AuthenticatorID` opcional en `Session` y el método:
```go
// EnablePasskey attaches a virtual CTAP2 platform authenticator with user verification to this session's browser context.
func (s *Session) EnablePasskey() *Session {
	s.app.t.Helper()
	if s.passkeyAuthID != "" {
		return s
	}
	var id webauthn.AuthenticatorID
	s.do("enable passkey", chromedp.ActionFunc(func(ctx context.Context) error {
		if err := webauthn.Enable().Do(ctx); err != nil {
			return err
		}
		var err error
		id, err = webauthn.AddVirtualAuthenticator(&webauthn.VirtualAuthenticatorOptions{
			Protocol:                    webauthn.AuthenticatorProtocolCtap2,
			Transport:                   webauthn.AuthenticatorTransportInternal,
			HasResidentKey:              true,
			HasUserVerification:         true,
			IsUserVerified:              true,
			AutomaticPresenceSimulation: true,
		}).Do(ctx)
		return err
	}))
	s.passkeyAuthID = id
	return s
}
```

### Etapa 2 — Prueba de humo y documentación
Archivos: `passkey_test.go` (o `tests/passkey_test.go`), `docs/TESTS.md`, `README.md`, `docs/ARCHITECTURE.md`.
- Agregar prueba que abra una página HTTPS local en `apptest`, llame `ses.EnablePasskey()` y ejecute `navigator.credentials.create` + `navigator.credentials.get` verificando que completa sin error.
- Actualizar `README.md`, `docs/ARCHITECTURE.md` y `docs/TESTS.md`.

## Verificación de entrega
- `gotest` en verde.
