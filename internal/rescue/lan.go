package rescue

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
)

// LAN lets one device on the network in, by the PIN the stick's console
// shows, when the stick's own screen does not start.
type LAN struct {
	mu      sync.Mutex
	pin     string
	session string
	fails   int
	// show puts a PIN on the console, the first one and every new one.
	show func(pin string)
}

// sessionCookie carries the session of the device the PIN let in.
const sessionCookie = "bv-rescue"

// maxFails is how many wrong PINs a PIN survives; then the console shows a
// new one.
const maxFails = 5

// NewLAN makes the first PIN and has show put it on the console.
func NewLAN(show func(pin string)) *LAN {
	l := &LAN{show: show}
	l.renew()
	return l
}

func (l *LAN) renew() {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	l.pin, l.fails = fmt.Sprintf("%06d", n.Int64()), 0
	l.show(l.pin)
}

// PIN is the PIN the console shows.
func (l *LAN) PIN() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pin
}

// SignIn lets in the device that typed pin, in place of the one before. It
// answers the session for the cookie, "" for a wrong PIN.
func (l *LAN) SignIn(pin string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if subtle.ConstantTimeCompare([]byte(pin), []byte(l.pin)) != 1 {
		if l.fails++; l.fails >= maxFails {
			l.renew()
		}
		return ""
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	l.session, l.fails = hex.EncodeToString(b), 0
	return l.session
}

func (l *LAN) in(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.session != "" && subtle.ConstantTimeCompare([]byte(c.Value), []byte(l.session)) == 1
}

// Gate lets through to next only the device the PIN let in. The pages
// themselves load for anyone, so the PIN page can show; a page of the stick
// asked for without a session leads there.
func (l *LAN) Gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/rescue/pin" && r.Method == http.MethodPost:
			l.handlePIN(w, r)
		case l.in(r):
			next.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/"):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"reason":"pin"}`))
		case r.URL.Path == "/" || r.URL.Path == "/rescue" || strings.HasPrefix(r.URL.Path, "/rescue/") && r.URL.Path != "/rescue/pin":
			http.Redirect(w, r, "/rescue/pin", http.StatusFound)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func (l *LAN) handlePIN(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false}`))
		return
	}
	session := l.SignIn(strings.TrimSpace(body.PIN))
	if session == "" {
		_, _ = w.Write([]byte(`{"ok":false,"reason":"pin"}`))
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: session, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	_, _ = w.Write([]byte(`{"ok":true}`))
}
