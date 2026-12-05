package http

import (
	"cmp"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/model"
)

const localhost = "127.0.0.1"

// AvailableIPs lists this machine's IPv4 addresses that other devices could reach, private LAN
// addresses first. Loopback and link-local (169.254.x.x) addresses are left out.
func AvailableIPs() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return []string{localhost}
	}

	var private, public []string

	for _, address := range addrs {
		ipNet, ok := address.(*net.IPNet)
		if !ok || ipNet.IP.To4() == nil || ipNet.IP.IsLoopback() || ipNet.IP.IsLinkLocalUnicast() {
			continue
		}

		if ipNet.IP.IsPrivate() {
			private = append(private, ipNet.IP.String())
		} else {
			public = append(public, ipNet.IP.String())
		}
	}

	if ips := slices.Concat(private, public); len(ips) > 0 {
		return ips
	}

	return []string{localhost}
}

// ListenAddress is the host:port a library is shared on.
func ListenAddress(library *model.Library) string {
	return Address(library.IP, library.Port)
}

// Address is the host:port to listen on. An empty IP means every interface, and an unset port the
// default share port.
func Address(ip string, port uint16) string {
	return net.JoinHostPort(cmp.Or(ip, "::"), strconv.Itoa(int(cmp.Or(port, model.DefaultSharePort))))
}

// ShareURL returns the URL other instances use to sync a shared library.
func ShareURL(library *model.Library) string {
	return AddressURL(ListenAddress(library), library.Token)
}

// AddressURL returns the URL for a server listening on address, with a share token when given. One
// listening on every interface is advertised on this machine's most likely LAN address.
func AddressURL(address string, token string) string {
	host, port, _ := net.SplitHostPort(address)
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = AvailableIPs()[0]
	}

	u := url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}
	if token != "" {
		u.RawQuery = url.Values{"token": {token}}.Encode()
	}

	return u.String()
}

// LibraryShareURL returns the URL others use to sync a library, or "" when it isn't shared: this
// instance's address for a library it serves, or its server's for a server library the server shares.
func LibraryShareURL(library *model.Library, servers []*model.Server) string {
	if library.Served() {
		return ShareURL(library)
	}

	if library.ServerLibrary == nil || !library.ServerLibrary.Served() {
		return ""
	}

	for _, server := range servers {
		if server.ID == library.ServerID {
			return strings.TrimRight(server.URL, "/") + "?" + url.Values{"token": {library.ServerLibrary.Token}}.Encode()
		}
	}

	return ""
}
