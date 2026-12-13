package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

type obj = map[string]any

func decode(s string) (string, error) {
	for _, e := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		b, err := e.DecodeString(strings.TrimRight(s, "="))
		if err == nil {
			return string(b), nil
		}
	}
	return "", errors.New("invalid base64 in link")
}

func parseLink(link string) (obj, error) {
	scheme, body, ok := strings.Cut(strings.TrimSpace(link), "://")
	if !ok {
		return nil, errors.New("expected a share link")
	}
	body, _, _ = strings.Cut(body, "#")
	q := url.Values{}
	var host, id, method string
	var port int
	if scheme == "vmess" {
		raw, err := decode(body)
		var v obj
		if err != nil || json.Unmarshal([]byte(raw), &v) != nil {
			return nil, errors.New("invalid VMess JSON")
		}
		field := func(k string) string {
			switch x := v[k].(type) {
			case string:
				return x
			case float64:
				return strconv.Itoa(int(x))
			}
			return ""
		}
		host, id = field("add"), field("id")
		port, _ = strconv.Atoi(field("port"))
		for _, k := range []string{"host", "path", "sni", "fp", "alpn", "scy"} {
			q.Set(k, field(k))
		}
		q.Set("type", field("net"))
		q.Set("security", field("tls"))
		if field("net") == "grpc" {
			q.Set("serviceName", field("path"))
		}
	} else {
		if scheme == "ss" && !strings.Contains(body, "@") {
			raw, err := decode(body)
			if err != nil {
				return nil, err
			}
			i := strings.LastIndex(raw, "@")
			if i < 1 {
				return nil, errors.New("invalid Shadowsocks address")
			}
			auth, addr := raw[:i], raw[i+1:]
			body = base64.RawURLEncoding.EncodeToString([]byte(auth)) + "@" + addr
		}
		u, err := url.Parse(scheme + "://" + body)
		if err != nil || u.User == nil {
			return nil, errors.New("invalid share link or missing credentials")
		}
		host, id = u.Hostname(), u.User.Username()
		port, _ = strconv.Atoi(u.Port())
		q, err = url.ParseQuery(u.RawQuery)
		if err != nil {
			return nil, errors.New("invalid query parameters")
		}
		if scheme == "ss" {
			if q.Get("plugin") != "" {
				return nil, errors.New("Shadowsocks plugins are unsupported")
			}
			if pass, ok := u.User.Password(); ok {
				method, id = id, pass
			} else {
				auth, err := decode(id)
				if err != nil {
					return nil, err
				}
				method, id, _ = strings.Cut(auth, ":")
			}
			if method == "" {
				return nil, errors.New("missing Shadowsocks cipher")
			}
		} else if _, ok := u.User.Password(); ok {
			return nil, errors.New("encode special characters in credentials")
		}
	}
	if port < 1 || port > 65535 || host == "" || id == "" {
		return nil, errors.New("missing server, valid port or credentials")
	}
	server := obj{"address": host, "port": port}
	settings := obj{}
	sec := q.Get("security")
	switch scheme {
	case "ss":
		scheme = "shadowsocks"
		server["method"] = method
		server["password"] = id
		settings["servers"] = []obj{server}
	case "trojan":
		server["password"] = id
		settings["servers"] = []obj{server}
		if sec == "" {
			sec = "tls"
		}
	case "vless", "vmess":
		user := obj{"id": id}
		if scheme == "vless" {
			user["encryption"] = fallback(q.Get("encryption"), "none")
			if flow := q.Get("flow"); flow != "" {
				user["flow"] = flow
			}
		} else {
			user["security"] = fallback(q.Get("scy"), "auto")
		}
		server["users"] = []obj{user}
		settings["vnext"] = []obj{server}
	default:
		return nil, errors.New("supported links: vless, ss, trojan, vmess")
	}
	network := fallback(q.Get("type"), "tcp")
	stream := obj{"network": network, "security": fallback(sec, "none")}
	sni := fallback(q.Get("sni"), fallback(q.Get("host"), host))
	switch sec {
	case "", "none":
	case "tls":
		tls := obj{"serverName": sni}
		if fp := q.Get("fp"); fp != "" {
			tls["fingerprint"] = fp
		}
		if alpn := q.Get("alpn"); alpn != "" {
			tls["alpn"] = strings.Split(alpn, ",")
		}
		stream["tlsSettings"] = tls
	case "reality":
		if q.Get("pbk") == "" || q.Get("sni") == "" {
			return nil, errors.New("REALITY requires pbk and sni")
		}
		stream["realitySettings"] = obj{"serverName": sni, "fingerprint": fallback(q.Get("fp"), "chrome"), "password": q.Get("pbk"), "shortId": q.Get("sid"), "spiderX": q.Get("spx")}
	default:
		return nil, errors.New("unsupported transport security")
	}
	switch network {
	case "tcp", "raw":
		if h := q.Get("headerType"); h != "" && h != "none" {
			return nil, errors.New("unsupported TCP header")
		}
	case "ws", "xhttp":
		ws := obj{"path": fallback(q.Get("path"), "/"), "host": q.Get("host")}
		if network == "xhttp" {
			if q.Get("extra") != "" {
				return nil, errors.New("XHTTP extra options need a custom outbound")
			}
			ws["mode"] = fallback(q.Get("mode"), "auto")
		}
		stream[network+"Settings"] = ws
	case "grpc":
		stream["grpcSettings"] = obj{"serviceName": q.Get("serviceName"), "authority": q.Get("authority"), "multiMode": q.Get("mode") == "multi"}
	default:
		return nil, errors.New("unsupported transport")
	}
	return obj{"protocol": scheme, "settings": settings, "streamSettings": stream}, nil
}

func fallback(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func configuration(raw string) ([]byte, error) {
	var outbound obj
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		if json.Unmarshal([]byte(raw), &outbound) != nil {
			return nil, errors.New("invalid outbound JSON")
		}
		if list, ok := outbound["outbounds"].([]any); ok && len(list) == 1 {
			outbound, _ = list[0].(obj)
		}
		switch outbound["protocol"] {
		case "vless", "vmess", "shadowsocks", "trojan":
		default:
			return nil, errors.New("supply one trusted Xray proxy outbound")
		}
	} else {
		var err error
		outbound, err = parseLink(raw)
		if err != nil {
			return nil, err
		}
	}
	in := func(protocol, addr string) obj {
		host, p, _ := net.SplitHostPort(addr)
		port, _ := strconv.Atoi(p)
		return obj{"listen": host, "port": port, "protocol": protocol, "settings": obj{}}
	}
	return json.MarshalIndent(obj{"log": obj{"loglevel": "warning"}, "inbounds": []obj{in("socks", socksAddr), in("http", httpAddr)}, "outbounds": []obj{outbound}}, "", "  ")
}
