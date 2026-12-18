package config

import (
	"errors"
	"os"
	fp "path/filepath"
	"reflect"
	"testing"
)

func writeDummyCertFiles(d string) {
	os.WriteFile(fp.Join(d, "ca.crt"), []byte("dummy"), 0600)
	os.WriteFile(fp.Join(d, "cert.pem"), []byte("dummy"), 0600)
	os.WriteFile(fp.Join(d, "key.pem"), []byte("dummy"), 0600)
	os.WriteFile(fp.Join(d, "ta.pem"), []byte("dummy"), 0600)
}

func TestOptions_String(t *testing.T) {
	type fields struct {
		Remote    string
		Port      string
		Proto     Proto
		Username  string
		Password  string
		CA        string
		Cert      string
		Key       string
		TLSAuth   string
		Cipher    string
		Auth      string
		TLSMaxVer string

		Compress   Compression
		ProxyOBFS4 string
	}
	tests := []struct {
		name   string
		fields fields
		want   string
	}{
		{
			name:   "empty cipher",
			fields: fields{},
			want:   "",
		},
		{
			name: "proto tcp",
			fields: fields{
				Cipher: "AES-128-GCM",
				Auth:   "sha512",
				Proto:  ProtoTCP,
			},
			want: "V4,dev-type tun,link-mtu 1549,tun-mtu 1500,proto TCPv4,cipher AES-128-GCM,auth sha512,keysize 128,key-method 2,tls-client",
		},
		{
			name: "compress stub",
			fields: fields{
				Cipher:   "AES-128-GCM",
				Auth:     "sha512",
				Proto:    ProtoUDP,
				Compress: CompressionStub,
			},
			want: "V4,dev-type tun,link-mtu 1549,tun-mtu 1500,proto UDPv4,cipher AES-128-GCM,auth sha512,keysize 128,key-method 2,tls-client,compress stub",
		},
		{
			name: "compress lzo-no",
			fields: fields{
				Cipher:   "AES-128-GCM",
				Auth:     "sha512",
				Proto:    ProtoUDP,
				Compress: CompressionLZONo,
			},
			want: "V4,dev-type tun,link-mtu 1549,tun-mtu 1500,proto UDPv4,cipher AES-128-GCM,auth sha512,keysize 128,key-method 2,tls-client,lzo-comp no",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := &OpenVPNOptions{
				Remote:      tt.fields.Remote,
				Port:        tt.fields.Port,
				Proto:       tt.fields.Proto,
				Username:    tt.fields.Username,
				Password:    tt.fields.Password,
				CAPath:      tt.fields.CA,
				CertPath:    tt.fields.Cert,
				KeyPath:     tt.fields.Key,
				TLSAuthPath: tt.fields.TLSAuth,
				Compress:    tt.fields.Compress,
				Cipher:      tt.fields.Cipher,
				Auth:        tt.fields.Auth,
				TLSMaxVer:   tt.fields.TLSMaxVer,
				ProxyOBFS4:  tt.fields.ProxyOBFS4,
			}
			if got := o.ServerOptionsString(); got != tt.want {
				t.Errorf("Options.string() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGetOptionsFromLines(t *testing.T) {
	t.Run("valid options return a valid option object", func(t *testing.T) {
		d := t.TempDir()
		l := []string{
			"remote 0.0.0.0 1194",
			"cipher AES-256-GCM",
			"auth SHA512",
			"ca ca.crt",
			"cert cert.pem",
			"key key.pem",
			"tls-auth ta.pem",
		}
		writeDummyCertFiles(d)
		opt, err := getOptionsFromLines(l, d)
		if err != nil {
			t.Errorf("Good options should not fail: %s", err)
		}
		if opt.Cipher != "AES-256-GCM" {
			t.Errorf("Cipher not what expected")
		}
		if opt.Auth != "SHA512" {
			t.Errorf("Auth not what expected")
		}
		if opt.Compress != CompressionEmpty {
			t.Errorf("Expected compression empty")
		}
	})
}

func TestGetOptionsFromLinesInlineCerts(t *testing.T) {
	t.Run("inline credentials are correctlyparsed", func(t *testing.T) {
		l := []string{
			"<ca>",
			"ca_string",
			"</ca>",
			"<cert>",
			"cert_string",
			"</cert>",
			"<key>",
			"key_string",
			"</key>",
			"<tls-auth>",
			"ta_string",
			"</tls-auth>",
		}
		o, err := getOptionsFromLines(l, "")
		if err != nil {
			t.Errorf("Good options should not fail: %s", err)
		}
		if string(o.CA) != "ca_string\n" {
			t.Errorf("Expected ca_string, got: %s.", string(o.CA))
		}
		if string(o.Cert) != "cert_string\n" {
			t.Errorf("Expected cert_string, got: %s.", string(o.Cert))
		}
		if string(o.Key) != "key_string\n" {
			t.Errorf("Expected key_string, got: %s.", string(o.Key))
		}
		if string(o.TLSAuth) != "ta_string\n" {
			t.Errorf("Expected ta_string, got: %s.", string(o.Key))
		}
	})
}

func TestGetOptionsFromLinesNoFiles(t *testing.T) {
	t.Run("getting certificatee should fail if no file passed", func(t *testing.T) {
		l := []string{"ca ca.crt"}
		if _, err := getOptionsFromLines(l, t.TempDir()); err == nil {
			t.Errorf("Should fail if no files provided")
		}
	})
}

func TestGetOptionsNoCompression(t *testing.T) {
	t.Run("compress is parsed as literal empty", func(t *testing.T) {
		l := []string{"compress"}
		o, err := getOptionsFromLines(l, t.TempDir())
		if err != nil {
			t.Errorf("Should not fail: compress")
		}
		if o.Compress != "empty" {
			t.Errorf("Expected compress==empty")
		}
	})
}

func TestGetOptionsCompressionStub(t *testing.T) {
	t.Run("compress stub is parsed as stub", func(t *testing.T) {
		l := []string{"compress stub"}
		o, err := getOptionsFromLines(l, t.TempDir())
		if err != nil {
			t.Errorf("Should not fail: compress stub")
		}
		if o.Compress != "stub" {
			t.Errorf("expected compress==stub")
		}
	})
}

func TestGetOptionsCompressionBad(t *testing.T) {
	t.Run("an unknown compression options should fail", func(t *testing.T) {
		l := []string{"compress foo"}
		_, err := getOptionsFromLines(l, t.TempDir())
		if err == nil {
			t.Errorf("Unknown compress: should fail")
		}
	})
}

func TestGetOptionsCompressLZO(t *testing.T) {
	t.Run("comp-lzo no is parsed as lzo-no", func(t *testing.T) {
		l := []string{"comp-lzo no"}
		o, err := getOptionsFromLines(l, t.TempDir())
		if err != nil {
			t.Errorf("Should not fail: lzo-comp no")
		}
		if o.Compress != "lzo-no" {
			t.Errorf("expected compress=lzo-no")
		}
	})
}

func TestGetOptionsBadRemote(t *testing.T) {
	t.Run("empty remote should fail", func(t *testing.T) {
		l := []string{"remote"}
		_, err := getOptionsFromLines(l, t.TempDir())
		if err == nil {
			t.Errorf("Should fail: malformed remote")
		}
	})
}

func TestGetOptionsBadCipher(t *testing.T) {
	t.Run("empty cipher should fail", func(t *testing.T) {
		l := []string{"cipher"}
		_, err := getOptionsFromLines(l, t.TempDir())
		if err == nil {
			t.Errorf("Should fail: malformed cipher")
		}
	})

	t.Run("incorrect cipher should fail", func(t *testing.T) {
		l := []string{
			"cipher AES-111-CBC",
		}
		if _, err := getOptionsFromLines(l, t.TempDir()); err == nil {
			t.Errorf("Should fail: bad cipher")
		}
	})

	t.Run("AES-192-GCM is not supported by the data channel", func(t *testing.T) {
		l := []string{
			"cipher AES-192-GCM",
		}
		if _, err := getOptionsFromLines(l, t.TempDir()); err == nil {
			t.Errorf("Should fail: unsupported cipher")
		}
	})
}

func TestGetOptionsFromLinesWhitespace(t *testing.T) {
	t.Run("args separated by several spaces or tabs are parsed", func(t *testing.T) {
		l := []string{
			"remote  0.0.0.0\t1194",
			"cipher\tAES-256-GCM",
		}
		o, err := getOptionsFromLines(l, t.TempDir())
		if err != nil {
			t.Fatalf("Should not fail: %s", err)
		}
		if o.Remote != "0.0.0.0" || o.Port != "1194" {
			t.Errorf("unexpected remote: %s:%s", o.Remote, o.Port)
		}
		if o.Cipher != "AES-256-GCM" {
			t.Errorf("unexpected cipher: %s", o.Cipher)
		}
	})
}

func TestGetOptionsFromLinesNoCertKey(t *testing.T) {
	t.Run("cert and key stay nil when not in the profile", func(t *testing.T) {
		o, err := getOptionsFromLines([]string{"cipher AES-256-GCM"}, t.TempDir())
		if err != nil {
			t.Fatalf("Should not fail: %s", err)
		}
		if o.Cert != nil || o.Key != nil {
			t.Errorf("expected nil cert and key, got %v and %v", o.Cert, o.Key)
		}
	})
}

func TestGetOptionsFromLinesTLSCryptV2(t *testing.T) {
	t.Run("tls-crypt-v2 sets the path", func(t *testing.T) {
		d := t.TempDir()
		if err := os.WriteFile(fp.Join(d, "tc2.key"), []byte("dummy"), 0600); err != nil {
			t.Fatal(err)
		}
		o, err := getOptionsFromLines([]string{"tls-crypt-v2 tc2.key"}, d)
		if err != nil {
			t.Fatalf("Should not fail: %s", err)
		}
		if o.TLSCryptV2Path != fp.Join(d, "tc2.key") {
			t.Errorf("unexpected TLSCryptV2Path: %q", o.TLSCryptV2Path)
		}
	})
}

func Test_existsFile(t *testing.T) {
	d := t.TempDir()
	f := fp.Join(d, "file")
	if err := os.WriteFile(f, []byte("dummy"), 0600); err != nil {
		t.Fatal(err)
	}
	if !existsFile(f) {
		t.Errorf("existsFile(%q) = false, want true", f)
	}
	if existsFile(d) {
		t.Errorf("existsFile(%q) = true for a directory", d)
	}
	// a path below a regular file fails with an error other than ErrNotExist
	// on some systems (ENOTDIR): it must be rejected without panicking.
	if existsFile(fp.Join(f, "sub")) {
		t.Errorf("existsFile() = true for a path below a file")
	}
}

func TestGetOptionsComment(t *testing.T) {
	t.Run("a commented line is correctly parsed", func(t *testing.T) {
		l := []string{
			"cipher AES-256-GCM",
			"#cipher AES-128-GCM",
		}
		o, err := getOptionsFromLines(l, t.TempDir())
		if err != nil {
			t.Errorf("Should not fail: commented line")
		}
		if o.Cipher != "AES-256-GCM" {
			t.Errorf("Expected cipher: AES-256-GCM")
		}
	})
}

var dummyConfigFile = []byte(`proto udp
cipher AES-128-GCM
auth SHA1`)

func writeDummyConfigFile(dir string) (string, error) {
	f, err := os.CreateTemp(dir, "tmpfile-")
	if err != nil {
		return "", err
	}
	defer f.Close()
	f.Write(dummyConfigFile)
	return f.Name(), nil
}

func Test_ParseConfigFile(t *testing.T) {
	t.Run("a valid configfile should be correctly parsed", func(t *testing.T) {
		f, err := writeDummyConfigFile(t.TempDir())
		if err != nil {
			t.Fatal("ParseConfigFile(): cannot write cert needed for the test")
		}
		o, err := ReadConfigFile(f)
		if err != nil {
			t.Errorf("ParseConfigFile(): expected err=%v, got=%v", nil, err)
		}
		wantProto := ProtoUDP
		if o.Proto != wantProto {
			t.Errorf("ParseConfigFile(): expected Proto=%v, got=%v", wantProto, o.Proto)
		}
		wantCipher := "AES-128-GCM"
		if o.Cipher != wantCipher {
			t.Errorf("ParseConfigFile(): expected=%v, got=%v", wantCipher, o.Cipher)
		}
	})

	t.Run("an empty file path should error", func(t *testing.T) {
		if _, err := ReadConfigFile(""); err == nil {
			t.Errorf("expected error with empty file")
		}
	})

	t.Run("an http uri should fail", func(t *testing.T) {
		if _, err := ReadConfigFile("http://example.com"); err == nil {
			t.Errorf("expected error with http uri")
		}
	})
}

func Test_parseProto(t *testing.T) {
	t.Run("fail with empty array of strings", func(t *testing.T) {
		_, err := parseProto([]string{}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseProto(): wantErr: %v, got %v", wantErr, err)
		}
	})

	t.Run("two parts should fail", func(t *testing.T) {
		_, err := parseProto([]string{"foo", "bar"}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseProto(): wantErr %v, got %v", wantErr, err)
		}
	})

	t.Run("proto udp is parsed as udp", func(t *testing.T) {
		opt := &OpenVPNOptions{}
		o, err := parseProto([]string{"udp"}, opt)
		if !errors.Is(err, nil) {
			t.Errorf("parseProto(): wantErr: %v, got %v", nil, err)
		}
		if o.Proto != ProtoUDP {
			t.Errorf("parseProto(): wantErr %v, got %v", nil, err)
		}
	})

	t.Run("proto tcp is parsed as tcp", func(t *testing.T) {
		opt := &OpenVPNOptions{}
		o, err := parseProto([]string{"tcp"}, opt)
		if !errors.Is(err, nil) {
			t.Errorf("parseProto(): wantErr: %v, got %v", nil, err)
		}
		if o.Proto != ProtoTCP {
			t.Errorf("parseProto(): wantErr %v, got %v", nil, err)
		}
	})

	t.Run("unknown proto fails", func(t *testing.T) {
		opt := &OpenVPNOptions{}
		_, err := parseProto([]string{"kcp"}, opt)
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseProto(): wantErr: %v, got %v", ErrBadConfig, err)
		}
	})
}

func Test_parseProxyOBFS4(t *testing.T) {
	t.Run("with empty parts", func(t *testing.T) {
		_, err := parseProxyOBFS4([]string{}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseProxyOBFS4(): wantErr: %v, got %v", wantErr, err)
		}
	})

	t.Run("with an obfs4 string", func(t *testing.T) {
		// TODO(ainghazal): this test must change when the function starts validating the obfs4 url
		opt := &OpenVPNOptions{}
		obfs4Uri := "obfs4://foobar"
		o, err := parseProxyOBFS4([]string{obfs4Uri}, opt)
		var wantErr error
		if !errors.Is(err, wantErr) {
			t.Errorf("parseProxyOBFS4(): wantErr: %v, got %v", wantErr, err)
		}
		if o.ProxyOBFS4 != obfs4Uri {
			t.Errorf("parseProxyOBFS4(): want %v, got %v", obfs4Uri, opt.ProxyOBFS4)
		}
	})
}

func Test_parseCA(t *testing.T) {
	t.Run("more than one part should fail", func(t *testing.T) {
		_, err := parseCA([]string{"one", "two"}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCA(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("empty part should fail", func(t *testing.T) {
		_, err := parseCA([]string{}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCA(): want %v, got %v", wantErr, err)
		}
	})
}

func Test_parseCert(t *testing.T) {
	t.Run("more than one part should fail", func(t *testing.T) {
		_, err := parseCert([]string{"one", "two"}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCert(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("empty parts should fail", func(t *testing.T) {
		_, err := parseCert([]string{}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCert(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("non-existent cert should fail", func(t *testing.T) {
		_, err := parseCert([]string{"/tmp/nonexistent"}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCert(): want %v, got %v", wantErr, err)
		}
	})
}

func Test_parseKey(t *testing.T) {
	t.Run("more than one part should fail", func(t *testing.T) {
		_, err := parseKey([]string{"one", "two"}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseKey(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("empty parts should fail", func(t *testing.T) {
		_, err := parseKey([]string{}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseKey(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("non-existent key file path should fail", func(t *testing.T) {
		_, err := parseKey([]string{"/tmp/nonexistent"}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseKey(): want %v, got %v", wantErr, err)
		}
	})
}

func Test_parseTLSAuth(t *testing.T) {
	t.Run("more than one part should fail", func(t *testing.T) {
		_, err := parseTLSAuth([]string{"one", "two"}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCA(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("empty part should fail", func(t *testing.T) {
		_, err := parseTLSAuth([]string{}, &OpenVPNOptions{}, "")
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCA(): want %v, got %v", wantErr, err)
		}
	})
}

func Test_parseCompress(t *testing.T) {
	t.Run("more than one part should fail", func(t *testing.T) {
		_, err := parseCompress([]string{"one", "two"}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCompress(): want %v, got %v", wantErr, err)
		}
	})
}

func Test_parseCompLZO(t *testing.T) {
	t.Run("any other string than 'no' should fail", func(t *testing.T) {
		_, err := parseCompLZO([]string{"yes"}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCompLZO(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("no arguments should fail", func(t *testing.T) {
		_, err := parseCompLZO([]string{}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCompLZO(): want %v, got %v", wantErr, err)
		}
	})

	t.Run("more than one argument should fail", func(t *testing.T) {
		_, err := parseCompLZO([]string{"no", "no"}, &OpenVPNOptions{})
		wantErr := ErrBadConfig
		if !errors.Is(err, wantErr) {
			t.Errorf("parseCompLZO(): want %v, got %v", wantErr, err)
		}
	})
}

func Test_parseOption(t *testing.T) {
	t.Run("an unknown key should not return an error but fail gracefully", func(t *testing.T) {
		_, err := parseOption(&OpenVPNOptions{}, t.TempDir(), "unknownKey", []string{"a", "b"}, 0)
		if err != nil {
			t.Errorf("parseOption(): want %v, got %v", nil, err)
		}
	})
}

func Test_parseAuth(t *testing.T) {
	type args struct {
		p []string
		o *OpenVPNOptions
	}
	tests := []struct {
		name    string
		args    args
		wantErr error
	}{
		{
			name:    "should fail with empty array",
			args:    args{[]string{}, &OpenVPNOptions{}},
			wantErr: ErrBadConfig,
		},
		{
			name:    "should fail with 2-element array",
			args:    args{[]string{"foo", "bar"}, &OpenVPNOptions{}},
			wantErr: ErrBadConfig,
		},
		{
			name:    "should fail with lowercase option",
			args:    args{[]string{"sha1"}, &OpenVPNOptions{}},
			wantErr: ErrBadConfig,
		},
		{
			name:    "should fail with unknown option",
			args:    args{[]string{"SHA666"}, &OpenVPNOptions{}},
			wantErr: ErrBadConfig,
		},
		{
			name:    "should not fail with good option",
			args:    args{[]string{"SHA512"}, &OpenVPNOptions{}},
			wantErr: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseAuth(tt.args.p, tt.args.o); !errors.Is(err, tt.wantErr) {
				t.Errorf("parseAuth() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_parseAuthUser(t *testing.T) {
	makeCreds := func(credStr string) string {
		f, err := os.CreateTemp(t.TempDir(), "tmpfile-")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Write([]byte(credStr)); err != nil {
			t.Fatal(err)
		}
		return f.Name()
	}

	baseDir := func() string {
		return os.TempDir()
	}

	type args struct {
		p []string
		o *OpenVPNOptions
		d string
	}
	tests := []struct {
		name    string
		args    args
		wantErr error
	}{
		{
			name: "parse good auth",
			args: args{
				p: []string{makeCreds("foo\nbar\n")},
				o: &OpenVPNOptions{},
				d: baseDir(),
			},
			wantErr: nil,
		},
		{
			name: "path traversal should fail",
			args: args{
				p: []string{"/tmp/../etc/passwd"},
				o: &OpenVPNOptions{},
				d: baseDir(),
			},
			wantErr: ErrBadConfig,
		},
		{
			name: "parse empty file should fail",
			args: args{
				p: []string{""},
				o: &OpenVPNOptions{},
				d: baseDir(),
			},
			wantErr: ErrBadConfig,
		},
		{
			name: "parse empty parts should fail",
			args: args{
				p: []string{},
				o: &OpenVPNOptions{},
				d: baseDir(),
			},
			wantErr: ErrBadConfig,
		},
		{
			name: "parse less than two lines should fail",
			args: args{
				p: []string{makeCreds("foo\n")},
				o: &OpenVPNOptions{},
				d: baseDir(),
			},
			wantErr: ErrBadConfig,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseAuthUser(tt.args.p, tt.args.o, tt.args.d); !errors.Is(err, tt.wantErr) {
				t.Errorf("parseAuthUser() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// TODO(ainghazal): either check returned value or check mutation of the options argument.
func Test_parseTLSVerMax(t *testing.T) {
	type args struct {
		p []string
		o *OpenVPNOptions
	}
	tests := []struct {
		name    string
		args    args
		wantErr error
	}{
		{
			name:    "default",
			args:    args{o: &OpenVPNOptions{}},
			wantErr: nil,
		},
		{
			name:    "default with good tls opt",
			args:    args{p: []string{"1.2"}, o: &OpenVPNOptions{}},
			wantErr: nil,
		},
		{
			// TODO(ainghazal): this case should fail
			name:    "default with too many parts",
			args:    args{p: []string{"1.2", "1.3"}, o: &OpenVPNOptions{}},
			wantErr: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseTLSVerMax(tt.args.p, tt.args.o); !errors.Is(err, tt.wantErr) {
				t.Errorf("parseTLSVerMax() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func Test_getCredentialsFromFile(t *testing.T) {
	makeCreds := func(credStr string) string {
		f, err := os.CreateTemp(t.TempDir(), "tmpfile-")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.Write([]byte(credStr)); err != nil {
			t.Fatal(err)
		}
		return f.Name()
	}

	type args struct {
		path string
	}
	tests := []struct {
		name    string
		args    args
		want    []string
		wantErr error
	}{
		{
			name:    "should fail with non-existing file",
			args:    args{"/tmp/nonexistent"},
			want:    nil,
			wantErr: ErrBadConfig,
		},
		{
			name:    "should fail with empty file",
			args:    args{makeCreds("")},
			want:    nil,
			wantErr: ErrBadConfig,
		},
		{
			name:    "should fail with empty user",
			args:    args{makeCreds("\n\n")},
			want:    nil,
			wantErr: ErrBadConfig,
		},
		{
			name:    "should fail with empty pass",
			args:    args{makeCreds("user\n\n")},
			want:    nil,
			wantErr: ErrBadConfig,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getCredentialsFromFile(tt.args.path)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("getCredentialsFromFile() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("getCredentialsFromFile() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_isSubdir(t *testing.T) {
	base := t.TempDir()
	bar := fp.Join(base, "bar")
	baz := fp.Join(bar, "baz")
	barx := fp.Join(base, "barx")
	for _, d := range []string{baz, barx} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	sep := string(fp.Separator)

	type args struct {
		parent string
		sub    string
	}
	tests := []struct {
		name    string
		args    args
		want    bool
		wantErr bool
	}{
		{
			name: "sunny path",
			args: args{
				parent: bar,
				sub:    baz,
			},
			want:    true,
			wantErr: false,
		},
		{
			name: "same dir",
			args: args{
				parent: bar,
				sub:    bar,
			},
			want:    true,
			wantErr: false,
		},
		{
			name: "same dir w/ slash",
			args: args{
				parent: bar,
				sub:    bar + sep,
			},
			want:    true,
			wantErr: false,
		},
		{
			name: "not subdir",
			args: args{
				parent: bar,
				sub:    base,
			},
			want:    false,
			wantErr: false,
		},
		{
			name: "path traversal",
			args: args{
				parent: bar,
				sub:    bar + sep + "." + sep + ".." + sep,
			},
			want:    false,
			wantErr: false,
		},
		{
			name: "sibling sharing the prefix",
			args: args{
				parent: bar,
				sub:    barx,
			},
			want:    false,
			wantErr: false,
		},
		{
			name: "non-existent path",
			args: args{
				parent: bar,
				sub:    fp.Join(bar, "nonexistent"),
			},
			want:    false,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := isSubdir(tt.args.parent, tt.args.sub)
			if (err != nil) != tt.wantErr {
				t.Errorf("isSubdir() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("isSubdir() = %v, want %v", got, tt.want)
			}
		})
	}

	t.Run("symlink pointing outside", func(t *testing.T) {
		link := fp.Join(bar, "link")
		if err := os.Symlink(barx, link); err != nil {
			t.Skip("cannot create symlinks:", err)
		}
		got, err := isSubdir(bar, link)
		if err != nil || got {
			t.Errorf("isSubdir() = %v, %v; want false, nil", got, err)
		}
	})
}

func TestOpenVPNOptions_ShouldLoadCertsFromPath(t *testing.T) {
	t.Run("cert key and ca strings should return true", func(t *testing.T) {
		opt := OpenVPNOptions{CAPath: "/path", KeyPath: "/path", CertPath: "/path"}
		if !opt.ShouldLoadCertsFromPath() {
			t.Error("expected true")
		}
	})
	t.Run("one of the three missing should return false", func(t *testing.T) {
		opt := OpenVPNOptions{CAPath: "", KeyPath: "/path", CertPath: "/path"}
		if opt.ShouldLoadCertsFromPath() {
			t.Error("expected false")
		}
	})
	t.Run("none set of ca key cert should return false", func(t *testing.T) {
		opt := OpenVPNOptions{CAPath: "", KeyPath: "", CertPath: ""}
		if opt.ShouldLoadCertsFromPath() {
			t.Error("expected false")
		}
	})
}

func TestOpenVPNOptions_HasAuthInfo(t *testing.T) {
	t.Run("username and password should return true", func(t *testing.T) {
		opt := OpenVPNOptions{Username: "user", Password: "password"}
		if !opt.HasAuthInfo() {
			t.Error("expected true")
		}
	})
	t.Run("paths for ca cert and key should return true", func(t *testing.T) {
		opt := OpenVPNOptions{CAPath: "/path]", KeyPath: "/path", CertPath: "/path"}
		if !opt.HasAuthInfo() {
			t.Error("expected true")
		}
	})
	t.Run("non-empty ca, cert and key should return true", func(t *testing.T) {
		opt := OpenVPNOptions{CA: []byte("stuff"), Key: []byte("stuff"), Cert: []byte("/path")}
		if !opt.HasAuthInfo() {
			t.Error("expected true")
		}
	})
	t.Run("empty values should return false", func(t *testing.T) {
		opt := OpenVPNOptions{}
		if opt.HasAuthInfo() {
			t.Error("expected false")
		}
	})
}
