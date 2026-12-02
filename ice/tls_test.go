/*
--------------------------------
@Create 2026/12/02 19:30
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:30
@Description SSL endpoint 与 IceSSL 校验行为测试
--------------------------------
使用运行时生成的自签名 CA/服务端证书验证：

  - IceSSL.CAs 指定 CA 时 ssl endpoint 握手成功；
  - VerifyPeer=0 时跳过校验也可成功；
  - 未配置 CA 且默认 VerifyPeer=2 时握手失败并映射为 ConnectFailedException。
*/

package ice_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Geassgo/icego/ice"
	"github.com/Geassgo/icego/internal/protocol"
)

// testCertificate 是测试用 CA 与服务端证书。
type testCertificate struct {
	// caPEM CA 证书 PEM。
	caPEM []byte
	// server 服务端证书与私钥。
	server tls.Certificate
}

// newTestCertificate 生成自签名 CA 与由它签发的 127.0.0.1 服务端证书。
func newTestCertificate(t *testing.T) testCertificate {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "IceGo Test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create CA certificate: %v", err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatalf("parse CA certificate: %v", err)
	}

	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate server key: %v", err)
	}
	serverTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, serverTemplate, caCert, &serverKey.PublicKey, caKey)
	if err != nil {
		t.Fatalf("create server certificate: %v", err)
	}

	return testCertificate{
		caPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		server: tls.Certificate{
			Certificate: [][]byte{serverDER},
			PrivateKey:  serverKey,
		},
	}
}

// startFakeTLSServer 启动只处理一个 TLS 连接的假服务端。
func startFakeTLSServer(t *testing.T, cert tls.Certificate, handler func(net.Conn) error) *fakeServer {
	t.Helper()

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatalf("tls listen: %v", err)
	}
	s := &fakeServer{
		addr: ln.Addr().String(),
		ln:   ln,
		done: make(chan error, 1),
	}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			s.done <- err
			return
		}
		defer conn.Close()
		s.done <- handler(conn)
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return s
}

// sslProxyString 返回指向 TLS 假服务端的 Proxy 字符串。
func (s *fakeServer) sslProxyString(t *testing.T) string {
	t.Helper()
	host, port, err := net.SplitHostPort(s.addr)
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	return fmt.Sprintf("obj:ssl -h %s -p %s", host, port)
}

// serveOnePing 处理 ValidateConnection + 一次 ice_ping。
func serveOnePing(conn net.Conn) error {
	if err := writeMessage(conn, protocol.MsgValidateConnection, nil); err != nil {
		return err
	}
	_, body, err := readMessage(conn)
	if err != nil {
		return err
	}
	req, d, err := readRequest(body)
	if err != nil {
		return err
	}
	if err := d.EndEncapsulation(); err != nil {
		return err
	}
	return writeOkReply(conn, req.id)
}

// TestSSLWithCA 验证配置 CA 后 SSL 握手与调用成功。
func TestSSLWithCA(t *testing.T) {
	cert := newTestCertificate(t)
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caPath, cert.caPEM, 0o600); err != nil {
		t.Fatalf("write CA: %v", err)
	}

	srv := startFakeTLSServer(t, cert.server, serveOnePing)

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "3000"),
		ice.WithProperty("IceSSL.CAs", caPath),
	)
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.sslProxyString(t))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	if err := p.IcePing(context.Background()); err != nil {
		t.Fatalf("IcePing over SSL: %v", err)
	}
	srv.wait(t)
}

// TestSSLVerifyPeerZero 验证 VerifyPeer=0 时跳过证书校验。
func TestSSLVerifyPeerZero(t *testing.T) {
	cert := newTestCertificate(t)
	srv := startFakeTLSServer(t, cert.server, serveOnePing)

	comm, err := ice.NewCommunicator(
		ice.WithProperty("Ice.ConnectTimeout", "3000"),
		ice.WithProperty("IceSSL.VerifyPeer", "0"),
	)
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.sslProxyString(t))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	if err := p.IcePing(context.Background()); err != nil {
		t.Fatalf("IcePing over SSL (VerifyPeer=0): %v", err)
	}
	srv.wait(t)
}

// TestSSLVerifyFailure 验证未配置 CA 时握手失败并映射为 ConnectFailedException。
func TestSSLVerifyFailure(t *testing.T) {
	cert := newTestCertificate(t)
	srv := startFakeTLSServer(t, cert.server, serveOnePing)

	comm, err := ice.NewCommunicator(ice.WithProperty("Ice.ConnectTimeout", "3000"))
	if err != nil {
		t.Fatalf("NewCommunicator: %v", err)
	}
	defer comm.Destroy()

	p, err := comm.StringToProxy(srv.sslProxyString(t))
	if err != nil {
		t.Fatalf("StringToProxy: %v", err)
	}
	err = p.IcePing(context.Background())
	var target *ice.ConnectFailedException
	if !errors.As(err, &target) {
		t.Fatalf("err = %v, want ConnectFailedException", err)
	}
}
