//go:build screenshots

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// photograph joins the room in headless Chromium as an admin on a laptop and
// a guest on a phone, and takes the README's pictures.
func photograph(ctx context.Context, base, guestLink, adminLink, out string) error {
	browser, err := launch(ctx)
	if err != nil {
		return err
	}
	defer browser.close()

	// The laptop: Sam, an admin, asks for a song and gets the private prompt.
	laptop, err := browser.page(ctx, 1440, 900, 1, false)
	if err != nil {
		return err
	}
	if err := laptop.enter(ctx, adminLink, "Sam"); err != nil {
		return err
	}
	if err := laptop.say(ctx, "something upbeat by taylor swift"); err != nil {
		return err
	}
	if err := laptop.waitFor(ctx, `document.querySelector('.question button, [class*=question] button')`); err != nil {
		return err
	}
	if err := laptop.click(ctx, `[...document.querySelectorAll('button.chip')].find(b => b.textContent.trim().startsWith('Queue'))`); err != nil {
		return err
	}
	if err := laptop.shoot(ctx, filepath.Join(out, "chat.png")); err != nil {
		return err
	}

	// The phone: Ana, a guest, sees the room and then the queue.
	phone, err := browser.page(ctx, 390, 844, 2, true)
	if err != nil {
		return err
	}
	if err := phone.enter(ctx, guestLink, "Ana"); err != nil {
		return err
	}
	if err := phone.shoot(ctx, filepath.Join(out, "phone-chat.png")); err != nil {
		return err
	}
	if err := phone.click(ctx, `[...document.querySelectorAll('button.chip')].find(b => b.textContent.trim().startsWith('Queue'))`); err != nil {
		return err
	}
	if err := phone.shoot(ctx, filepath.Join(out, "phone-queue.png")); err != nil {
		return err
	}

	// The beamer: Sam's laptop turns into the big screen, mid-chorus. The same
	// session, so the wall does not show up as one more person in the room.
	if err := laptop.resize(ctx, 1920, 1080, 1, false); err != nil {
		return err
	}
	if err := laptop.open(ctx, base+"/chat/screen"); err != nil {
		return err
	}
	time.Sleep(6 * time.Second) // the cover, the lyrics, the visuals and the constellation settle
	return laptop.shoot(ctx, filepath.Join(out, "big-screen.png"))
}

// browser is headless Chromium and one DevTools connection to it.
type browser struct {
	cmd     *exec.Cmd
	profile string
	conn    *websocket.Conn

	mu      sync.Mutex
	next    int
	waiting map[int]chan json.RawMessage
}

func launch(ctx context.Context) (*browser, error) {
	profile, err := os.MkdirTemp("", "djalgorhythm-screenshots-")
	if err != nil {
		return nil, err
	}

	binary := os.Getenv("CHROMIUM")
	if binary == "" {
		binary = "chromium"
	}

	cmd := exec.CommandContext(ctx, binary, "--headless=new", "--remote-debugging-port=0",
		"--user-data-dir="+profile, "--no-first-run", "--hide-scrollbars", "--lang=en-US",
		"--force-color-profile=srgb", "about:blank")
	// A library path meant for this shell's tools (devenv puts ALSA on it)
	// would load libraries built against another glibc into Chromium.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "LD_LIBRARY_PATH=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting %s (set CHROMIUM): %w", binary, err)
	}

	b := &browser{cmd: cmd, profile: profile, waiting: map[int]chan json.RawMessage{}}

	// Chromium writes its port and the browser's socket path once it listens.
	var lines []string
	for range 100 {
		data, readErr := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		if lines = strings.Split(strings.TrimSpace(string(data)), "\n"); readErr == nil && len(lines) == 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if len(lines) != 2 {
		b.close()
		return nil, errors.New("chromium did not open its DevTools port")
	}

	conn, _, err := websocket.Dial(ctx, "ws://127.0.0.1:"+lines[0]+lines[1], nil)
	if err != nil {
		b.close()
		return nil, err
	}
	conn.SetReadLimit(-1)
	b.conn = conn
	go b.listen(ctx)

	return b, nil
}

func (b *browser) close() {
	if b.conn != nil {
		_ = b.conn.Close(websocket.StatusNormalClosure, "")
	}
	_ = b.cmd.Process.Kill()
	_ = b.cmd.Wait()
	_ = os.RemoveAll(b.profile)
}

func (b *browser) listen(ctx context.Context) {
	for {
		_, data, err := b.conn.Read(ctx)
		if err != nil {
			return
		}

		var reply struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(data, &reply) != nil || reply.ID == 0 {
			continue // an event
		}
		if reply.Error != nil {
			log.Printf("devtools error: %s", reply.Error)
		}

		b.mu.Lock()
		ch := b.waiting[reply.ID]
		delete(b.waiting, reply.ID)
		b.mu.Unlock()
		if ch != nil {
			ch <- reply.Result
		}
	}
}

// call sends one DevTools command, to the browser or to a page's session.
func (b *browser) call(ctx context.Context, session, method string, params any, result any) error {
	b.mu.Lock()
	b.next++
	id := b.next
	ch := make(chan json.RawMessage, 1)
	b.waiting[id] = ch
	b.mu.Unlock()

	msg := map[string]any{"id": id, "method": method, "params": params}
	if session != "" {
		msg["sessionId"] = session
	}
	data, _ := json.Marshal(msg)
	if err := b.conn.Write(ctx, websocket.MessageText, data); err != nil {
		return err
	}

	select {
	case raw := <-ch:
		if result != nil && raw != nil {
			return json.Unmarshal(raw, result)
		}
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("%s timed out", method)
	}
}

// page is a tab in a browser context of its own: its own cookies, so its own
// person in the room.
type page struct {
	b       *browser
	session string
}

func (b *browser) page(ctx context.Context, width, height int, scale float64, mobile bool) (*page, error) {
	var created struct {
		BrowserContextID string `json:"browserContextId"`
	}
	if err := b.call(ctx, "", "Target.createBrowserContext", map[string]any{}, &created); err != nil {
		return nil, err
	}

	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := b.call(ctx, "", "Target.createTarget",
		map[string]any{"url": "about:blank", "browserContextId": created.BrowserContextID}, &target); err != nil {
		return nil, err
	}

	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := b.call(ctx, "", "Target.attachToTarget",
		map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return nil, err
	}

	p := &page{b: b, session: attached.SessionID}

	return p, p.resize(ctx, width, height, scale, mobile)
}

func (p *page) resize(ctx context.Context, width, height int, scale float64, mobile bool) error {
	return p.b.call(ctx, p.session, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": scale, "mobile": mobile,
	}, nil)
}

func (p *page) open(ctx context.Context, link string) error {
	if err := p.b.call(ctx, p.session, "Page.navigate", map[string]any{"url": link}, nil); err != nil {
		return err
	}
	time.Sleep(time.Second)
	return nil
}

// enter opens an invite link, answers the name prompt and closes the two
// cards that follow a first name (the profile, then "how it works"), so the
// pictures show the chat.
func (p *page) enter(ctx context.Context, link, name string) error {
	if err := p.open(ctx, link); err != nil {
		return err
	}
	if err := p.waitFor(ctx, `document.querySelector('input[aria-label="Display name"]')`); err != nil {
		return err
	}
	if err := p.fill(ctx, `input[aria-label="Display name"]`, name); err != nil {
		return err
	}
	for range 2 {
		if err := p.waitFor(ctx, `document.querySelector('[role="dialog"] .primary')`); err != nil {
			return err
		}
		if err := p.click(ctx, `document.querySelector('[role="dialog"] .primary')`); err != nil {
			return err
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err := p.waitFor(ctx, `document.querySelector('input[aria-label="Message"]')`); err != nil {
		return err
	}
	time.Sleep(time.Second)
	return nil
}

func (p *page) say(ctx context.Context, text string) error {
	return p.fill(ctx, `input[aria-label="Message"]`, text)
}

// fill types into an input the way Svelte notices, then submits its form.
func (p *page) fill(ctx context.Context, selector, value string) error {
	return p.eval(ctx, fmt.Sprintf(`(() => {
		const el = document.querySelector(%s);
		Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, %s);
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.form.requestSubmit();
		return true;
	})()`, strconv.Quote(selector), strconv.Quote(value)), nil)
}

func (p *page) click(ctx context.Context, find string) error {
	if err := p.eval(ctx, "("+find+").click()", nil); err != nil {
		return err
	}
	time.Sleep(time.Second)
	return nil
}

func (p *page) waitFor(ctx context.Context, condition string) error {
	for range 100 {
		var ok bool
		if err := p.eval(ctx, "!!("+condition+")", &ok); err == nil && ok {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("never true: %s", condition)
}

func (p *page) eval(ctx context.Context, expression string, value any) error {
	var result struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	if err := p.b.call(ctx, p.session, "Runtime.evaluate",
		map[string]any{"expression": expression, "returnByValue": true}, &result); err != nil {
		return err
	}
	if result.ExceptionDetails != nil {
		return fmt.Errorf("script failed: %s", result.ExceptionDetails)
	}
	if value != nil && result.Result.Value != nil {
		return json.Unmarshal(result.Result.Value, value)
	}
	return nil
}

func (p *page) shoot(ctx context.Context, file string) error {
	time.Sleep(1500 * time.Millisecond) // transitions and images
	var shot struct {
		Data string `json:"data"`
	}
	if err := p.b.call(ctx, p.session, "Page.captureScreenshot", map[string]any{"format": "png"}, &shot); err != nil {
		return err
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return err
	}
	log.Printf("%s", file)
	return os.WriteFile(file, data, 0o644)
}
