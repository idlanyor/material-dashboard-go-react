package config

import "testing"

func TestDatabaseFromURI(t *testing.T) {
	cases := map[string]string{
		"mongodb+srv://u:p@cluster0.x.mongodb.net/app?retryWrites=true": "app",
		"mongodb://localhost:27017":                                     "test",
		"mongodb://h1:27017,h2:27017/shop?replicaSet=rs0":               "shop",
		"mongodb+srv://u:p@cluster0.x.mongodb.net?retryWrites=true":     "test",
		"": "test",
	}
	for uri, want := range cases {
		if got := DatabaseFromURI(uri); got != want {
			t.Errorf("DatabaseFromURI(%q) = %q, want %q", uri, got, want)
		}
	}
}

func TestValidateRejectsSampleSecret(t *testing.T) {
	for _, secret := range []string{"", "token", "secret"} {
		c := &Config{Store: "mongo", MongoURI: "mongodb://localhost", JWTSecret: secret}
		if _, err := c.Validate(); err == nil {
			t.Errorf("secret %q accepted", secret)
		}
	}
	c := &Config{Store: "mongo", MongoURI: "mongodb://localhost", JWTSecret: "0123456789abcdef0123456789abcdef", SMTPUser: "u", SMTPPassword: "p"}
	if w, err := c.Validate(); err != nil || len(w) != 0 {
		t.Errorf("good config: %v %v", w, err)
	}
}

func TestLegacyDBLink(t *testing.T) {
	t.Setenv("MONGODB_URI", "")
	t.Setenv("DB_LINK", "user:pw@cluster0.example.net/mydb")
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if c.MongoURI != "mongodb+srv://user:pw@cluster0.example.net/mydb?retryWrites=true&w=majority" || c.MongoDB != "mydb" {
		t.Errorf("got %q / %q", c.MongoURI, c.MongoDB)
	}
}
