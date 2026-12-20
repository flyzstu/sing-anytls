package anytls_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	anytls "github.com/anytls/sing-anytls"
	"github.com/anytls/sing-anytls/padding"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type echoService struct{}

func (echoService) NewConnectionEx(_ context.Context, c net.Conn, _, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	defer c.Close()
	_, _ = io.Copy(c, c)
}

type fixture struct {
	client *anytls.Client
	dials  atomic.Int64
}

func loopback(t testing.TB, cold bool) *fixture {
	return loopbackWithMinIdle(t, cold, 0)
}

func loopbackWithMinIdle(t testing.TB, cold bool, minIdleSession int) *fixture {
	t.Helper()
	// Reuse Go's loopback test certificate, with normal hostname verification.
	seed := httptest.NewTLSServer(nil)
	roots := x509.NewCertPool()
	roots.AddCert(seed.Certificate())
	cert := seed.TLS.Certificates[0]
	seed.Close()
	ln, err := tls.Listen("tcp4", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	const password = "local-benchmark"
	svc, err := anytls.NewService(anytls.ServiceConfig{Users: []anytls.User{{Name: "test", Password: password}}, Logger: logger.NOP(), PaddingScheme: padding.DefaultPaddingScheme, Handler: echoService{}})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				if err := svc.NewConnection(ctx, conn, M.SocksaddrFromNet(conn.RemoteAddr()), nil); err != nil && ctx.Err() == nil {
					t.Errorf("service: %v", err)
				}
			}()
		}
	}()
	f := new(fixture)
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}}
	f.client, err = anytls.NewClient(ctx, anytls.ClientConfig{Password: password, Logger: logger.NOP(), DisableReuse: cold, MinIdleSession: minIdleSession, DialOut: func(ctx context.Context) (net.Conn, error) {
		c, err := dialer.DialContext(ctx, "tcp4", ln.Addr().String())
		if err == nil {
			f.dials.Add(1)
		}
		return c, err
	}})
	t.Cleanup(func() {
		cancel()
		ln.Close()
		if f.client != nil {
			f.client.Close()
		}
		wg.Wait()
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) open(t testing.TB) net.Conn {
	c, err := f.client.CreateProxy(context.Background(), M.ParseSocksaddr("echo.invalid:443"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func exchange(c net.Conn, src, dst []byte) error {
	if n, err := c.Write(src); err != nil {
		return err
	} else if n != len(src) {
		return io.ErrShortWrite
	}
	if _, err := io.ReadFull(c, dst); err != nil {
		return err
	}
	if !bytes.Equal(src, dst) {
		return fmt.Errorf("echo mismatch")
	}
	return nil
}

func TestTLSReuse(t *testing.T) {
	f := loopback(t, false)
	ping := func() net.Conn {
		c := f.open(t)
		if err := exchange(c, []byte("ping"), make([]byte, 4)); err != nil {
			t.Fatal(err)
		}
		return c
	}
	for range 10 {
		ping().Close()
	}
	if n := f.dials.Load(); n != 1 {
		t.Fatalf("sequential dials: %d", n)
	}
	var live []net.Conn
	for range 16 {
		live = append(live, ping())
	}
	for _, c := range live {
		c.Close()
	}
	peak := f.dials.Load()
	ping().Close()
	if n := f.dials.Load(); n != peak {
		t.Fatalf("idle pool missed: %d -> %d", peak, n)
	}
	t.Logf("16 overlapping streams used %d TLS connections", peak)
}

func TestTLSReset(t *testing.T) {
	f := loopback(t, false)
	c := f.open(t)
	if err := exchange(c, []byte("ping"), make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if n := f.dials.Load(); n != 1 {
		t.Fatalf("initial dials: %d", n)
	}
	f.client.Reset()
	c = f.open(t)
	if err := exchange(c, []byte("ping"), make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if n := f.dials.Load(); n != 2 {
		t.Fatalf("dials after Reset: %d, want 2", n)
	}
}

func TestTLSResetMinIdleSession(t *testing.T) {
	f := loopbackWithMinIdle(t, false, 2)
	c := f.open(t)
	if err := exchange(c, []byte("ping"), make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	c.Close()
	f.client.Reset()
	c = f.open(t)
	if err := exchange(c, []byte("ping"), make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if n := f.dials.Load(); n != 2 {
		t.Fatalf("dials after Reset with MinIdleSession: %d, want 2", n)
	}
}

func TestTLSResetConcurrent(t *testing.T) {
	f := loopback(t, false)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 8 {
				c, err := f.client.CreateProxy(context.Background(), M.ParseSocksaddr("echo.invalid:443"))
				if err != nil {
					continue
				}
				if _, err = c.Write([]byte("ping")); err == nil {
					_, _ = io.ReadFull(c, make([]byte, 4))
				}
				c.Close()
			}
		}()
	}
	for range 10 {
		f.client.Reset()
		time.Sleep(time.Millisecond)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Reset concurrent deadlock")
	}
}

func BenchmarkTLS(b *testing.B) {
	for _, tc := range []struct {
		name             string
		size             int
		cold, persistent bool
	}{
		{"Cold", 64, true, false}, {"Reuse", 64, false, false}, {"Echo1K", 1024, false, true}, {"Echo64K", 65536, false, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			f := loopback(b, tc.cold)
			src := bytes.Repeat([]byte{0xa5}, tc.size)
			dst := make([]byte, len(src))
			var c net.Conn
			if !tc.cold {
				c = f.open(b)
				if err := exchange(c, src, dst); err != nil {
					b.Fatal(err)
				}
				if !tc.persistent {
					c.Close()
				}
			}
			start := f.dials.Load()
			b.ReportAllocs()
			b.SetBytes(int64(len(src) * 2))
			b.ResetTimer()
			for range b.N {
				if !tc.persistent {
					c = f.open(b)
				}
				if err := exchange(c, src, dst); err != nil {
					b.Fatal(err)
				}
				if !tc.persistent {
					c.Close()
				}
			}
			b.StopTimer()
			if tc.persistent {
				c.Close()
			}
			b.ReportMetric(float64(f.dials.Load()-start)/float64(b.N), "dials/op")
		})
	}
}

// BenchmarkTLSParallel exercises simultaneous checkout and return on one pool.
func BenchmarkTLSParallel(b *testing.B) {
	f := loopback(b, false)
	b.SetParallelism(4)
	b.SetBytes(2048)
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		src := bytes.Repeat([]byte{0x5a}, 1024)
		dst := make([]byte, len(src))
		for pb.Next() {
			c, err := f.client.CreateProxy(context.Background(), M.ParseSocksaddr("echo.invalid:443"))
			if err != nil {
				b.Error(err)
				return
			}
			err = exchange(c, src, dst)
			c.Close()
			if err != nil {
				b.Error(err)
				return
			}
		}
	})
	b.StopTimer()
	b.ReportMetric(float64(f.dials.Load()), "dials")
}
