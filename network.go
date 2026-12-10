package apptest

// LoseNetwork cuts this session's machine off the network, as a pulled cable or a dropped Wi-Fi: every open
// connection drops and new ones are refused. The app's server and every other session keep running.
//
// Example: doctor.LoseNetwork().FillField("reason", "dolor abdominal")
func (s *Session) LoseNetwork() *Session {
	s.app.t.Helper()
	s.net.cut()
	return s
}

// RegainNetwork gives this session's machine its network back.
//
// Example: doctor.RegainNetwork().ExpectPageText("Todo sincronizado")
func (s *Session) RegainNetwork() *Session {
	s.app.t.Helper()
	if err := s.net.restore(); err != nil {
		s.fail("regain network", err.Error())
	}
	return s
}

// StopServer stops the app's server as a crash does (the process is killed); its database stays. Every session
// loses the server until StartServer.
//
// Example: app.StopServer()
func (a *RunningApp) StopServer() {
	a.t.Helper()
	a.halt()
}

// StartServer starts the same server binary again, on the same port and database, and waits until it answers.
//
// Example: app.StartServer()
func (a *RunningApp) StartServer() {
	a.t.Helper()
	a.launch()
}

// RestartServer stops and starts the server: what an update does.
//
// Example: app.RestartServer()
func (a *RunningApp) RestartServer() {
	a.t.Helper()
	a.halt()
	a.launch()
}
