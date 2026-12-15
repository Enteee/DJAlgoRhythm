package webchat

import (
	"crypto/subtle"
	"net"
	"strconv"
	"strings"

	"djalgorhythm/internal/chat"
)

// invites holds the per-run join tokens and the URLs built from them.
//
// Tokens are minted fresh on every start and never persisted, so a leaked
// admin link stops working at the next restart. The trade-off is that a QR
// code printed on a poster is invalidated by a restart too.
type invites struct {
	guestToken string
	adminToken string
	// openJoin lets a join without any token in as a guest. The guest link
	// then carries no token, so it survives restarts and fits a captive portal
	// that has to send every phone to one fixed address.
	openJoin bool
	links    inviteLinks
}

// newInvites mints a guest and an admin token and renders their join URLs.
// With openJoin the guest link is the bare join path.
func newInvites(publicURL string, openJoin bool) (*invites, error) {
	guestToken, err := randomHex(inviteTokenSize)
	if err != nil {
		return nil, err
	}

	adminToken, err := randomHex(inviteTokenSize)
	if err != nil {
		return nil, err
	}

	guestLink := joinURL(publicURL, guestToken)
	if openJoin {
		guestLink = strings.TrimRight(publicURL, "/") + joinPath
	}

	return &invites{
		guestToken: guestToken,
		adminToken: adminToken,
		openJoin:   openJoin,
		links: inviteLinks{
			Guest: guestLink,
			Admin: joinURL(publicURL, adminToken),
		},
	}, nil
}

// joinURL renders the join link for a token.
func joinURL(base, token string) string {
	return strings.TrimRight(base, "/") + joinPath + "?t=" + token
}

// roleFor resolves an invite token to the role it grants. Comparison is
// constant-time so a wrong token leaks nothing through timing.
func (i *invites) roleFor(token string) (chat.Role, bool) {
	if token == "" {
		return chat.RoleMember, i.openJoin
	}

	if subtle.ConstantTimeCompare([]byte(token), []byte(i.adminToken)) == 1 {
		return chat.RoleAdmin, true
	}

	if subtle.ConstantTimeCompare([]byte(token), []byte(i.guestToken)) == 1 {
		return chat.RoleMember, true
	}

	return chat.RoleMember, false
}

// isHTTPS reports whether a base URL uses TLS, which decides whether session
// cookies may be marked Secure.
func isHTTPS(baseURL string) bool {
	return strings.HasPrefix(strings.ToLower(baseURL), "https://")
}

// wildcardHosts are bind addresses that are useless in an invite link because
// they do not identify a reachable machine.
var wildcardHosts = map[string]bool{
	"":        true,
	"0.0.0.0": true,
	"::":      true,
	"[::]":    true,
}

// ResolvePublicURL determines the base URL that invite links should point at.
//
// An explicitly configured value always wins. Otherwise the server's bind host
// is used, except for wildcard binds, where the primary LAN address is probed
// so that a QR code actually works from a phone on the same network.
func ResolvePublicURL(configured, host string, port int) string {
	if configured != "" {
		return strings.TrimRight(configured, "/")
	}

	if wildcardHosts[host] {
		if lan := primaryLANAddress(); lan != "" {
			host = lan
		} else {
			// Nothing better to offer; at least produce a working local link.
			host = "127.0.0.1"
		}
	}

	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}

// primaryLANAddress returns the first non-loopback IPv4 address of an
// interface that is up, or "" when none can be determined.
func primaryLANAddress() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}

	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		if address := firstIPv4(iface); address != "" {
			return address
		}
	}

	return ""
}

// firstIPv4 returns the first usable IPv4 address assigned to iface.
func firstIPv4(iface net.Interface) string {
	addresses, err := iface.Addrs()
	if err != nil {
		return ""
	}

	for _, address := range addresses {
		ipNet, ok := address.(*net.IPNet)
		if !ok {
			continue
		}

		ipv4 := ipNet.IP.To4()
		if ipv4 == nil || ipv4.IsLoopback() || ipv4.IsLinkLocalUnicast() {
			continue
		}

		return ipv4.String()
	}

	return ""
}
