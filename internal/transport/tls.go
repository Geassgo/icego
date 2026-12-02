/*
--------------------------------
@Create 2026/12/02 19:10
@Author lengpucheng<lpc@hll520.cn>
@Project icego
@Version 1.0.0 2026/12/02 19:10
@Description Ice SSL 客户端 TLS 配置构建
--------------------------------
根据 IceSSL.* 属性生成 crypto/tls 配置：

  - CAsFile：CA PEM，用于校验服务端证书；
  - CertFile/KeyFile：客户端证书与私钥（PEM，无口令）；
  - VerifyPeer：0 不校验、1 只校验证书链、2 校验证书链与主机名；
  - CheckCertName：VerifyPeer=2 时是否额外校验主机名。

v1 不支持 Ice 私有证书格式，也不支持口令保护私钥。

示例：

	cfg, err := transport.ClientConfig(transport.TLSOptions{
	    CAsFile:       "ca.pem",
	    VerifyPeer:    2,
	    CheckCertName: true,
	})
*/

package transport

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
)

// TLSOptions 描述客户端 TLS 配置来源。
type TLSOptions struct {
	// CAsFile CA 证书 PEM 路径；为空时使用系统根证书。
	CAsFile string
	// CertFile 客户端证书 PEM 路径；为空表示不使用客户端证书。
	CertFile string
	// KeyFile 客户端私钥 PEM 路径（无口令）。
	KeyFile string
	// VerifyPeer 校验级别：0 不校验、1 校验链、2 校验链与主机名。
	VerifyPeer int
	// CheckCertName VerifyPeer=2 时是否校验主机名。
	CheckCertName bool
}

// ClientConfig 构建客户端 TLS 配置。
//
// 返回的配置未设置 ServerName，调用方应按目标主机 Clone 后再设置。
//
// 示例：
//
//	cfg, err := transport.ClientConfig(opts)
//	if err != nil { return err }
//	cfg = cfg.Clone()
//	cfg.ServerName = "example.com"
func ClientConfig(o TLSOptions) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}

	if (o.CertFile == "") != (o.KeyFile == "") {
		return nil, errors.New("transport: IceSSL.CertFile and IceSSL.KeyFile must be set together")
	}
	if o.CertFile != "" {
		cert, err := tls.LoadX509KeyPair(o.CertFile, o.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("transport: load client certificate: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}

	var roots *x509.CertPool
	if o.CAsFile != "" {
		pem, err := os.ReadFile(o.CAsFile)
		if err != nil {
			return nil, fmt.Errorf("transport: read CA file: %w", err)
		}
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("transport: no certificate found in %s", o.CAsFile)
		}
		cfg.RootCAs = roots
	}

	verify := o.VerifyPeer
	switch {
	case verify <= 0:
		cfg.InsecureSkipVerify = true
	case verify == 1 || !o.CheckCertName:
		// 只校验证书链，不校验主机名。
		cfg.InsecureSkipVerify = true
		cfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			return verifyChain(roots, rawCerts)
		}
	}
	return cfg, nil
}

// verifyChain 只校验证书链，不校验主机名。
func verifyChain(roots *x509.CertPool, rawCerts [][]byte) error {
	if len(rawCerts) == 0 {
		return errors.New("transport: no peer certificate")
	}
	certs := make([]*x509.Certificate, len(rawCerts))
	for i, raw := range rawCerts {
		cert, err := x509.ParseCertificate(raw)
		if err != nil {
			return fmt.Errorf("transport: parse peer certificate: %w", err)
		}
		certs[i] = cert
	}

	pool := roots
	if pool == nil {
		system, err := x509.SystemCertPool()
		if err != nil {
			return fmt.Errorf("transport: load system cert pool: %w", err)
		}
		pool = system
	}
	intermediates := x509.NewCertPool()
	for _, cert := range certs[1:] {
		intermediates.AddCert(cert)
	}
	_, err := certs[0].Verify(x509.VerifyOptions{
		Roots:         pool,
		Intermediates: intermediates,
	})
	return err
}
