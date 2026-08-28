package do

import (
	"context"
	"strings"

	"github.com/digitalocean/godo"
)

type CertificateRow struct {
	ID       string
	Name     string
	Type     string
	State    string
	DNSNames string
	SHA1     string
	NotAfter string
	Created  string
}

type CreateCertificateReq struct {
	Name string
	// "lets_encrypt" (DNSNames) or "custom" (the PEM fields).
	Type             string
	DNSNames         []string
	LeafCertificate  string
	PrivateKey       string
	CertificateChain string
}

func (c *Client) ListCertificates(ctx context.Context) ([]CertificateRow, error) {
	var out []CertificateRow
	err := eachPage(func(opt *godo.ListOptions) (*godo.Response, error) {
		certs, resp, err := c.godo.Certificates.List(ctx, opt)
		if err != nil {
			return resp, err
		}
		for _, cert := range certs {
			out = append(out, CertificateRow{
				ID:       cert.ID,
				Name:     cert.Name,
				Type:     cert.Type,
				State:    cert.State,
				DNSNames: strings.Join(cert.DNSNames, ","),
				SHA1:     cert.SHA1Fingerprint,
				NotAfter: cert.NotAfter,
				Created:  cert.Created,
			})
		}
		return resp, nil
	})
	return out, err
}

func (c *Client) CreateCertificate(ctx context.Context, r CreateCertificateReq) (*godo.Certificate, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, errEmpty("certificate name")
	}
	if strings.TrimSpace(r.Type) == "custom" {
		if strings.TrimSpace(r.LeafCertificate) == "" {
			return nil, errEmpty("leaf certificate")
		}
		if strings.TrimSpace(r.PrivateKey) == "" {
			return nil, errEmpty("private key")
		}
		req := &godo.CertificateRequest{
			Name:            name,
			Type:            "custom",
			LeafCertificate: r.LeafCertificate,
			PrivateKey:      r.PrivateKey,
		}
		if strings.TrimSpace(r.CertificateChain) != "" {
			req.CertificateChain = r.CertificateChain
		}
		cert, _, err := c.godo.Certificates.Create(ctx, req)
		return cert, err
	}

	if len(r.DNSNames) == 0 {
		return nil, errString("at least one DNS name is required")
	}
	cert, _, err := c.godo.Certificates.Create(ctx, &godo.CertificateRequest{
		Name:     name,
		Type:     "lets_encrypt",
		DNSNames: r.DNSNames,
	})
	return cert, err
}

func (c *Client) DeleteCertificate(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errEmpty("certificate id")
	}
	_, err := c.godo.Certificates.Delete(ctx, id)
	return err
}
