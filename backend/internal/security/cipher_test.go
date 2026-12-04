package security

import "testing"

func TestEncryptDecrypt(t *testing.T) {
	cipher, err := NewCipher("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := cipher.Encrypt("p@ssw0rd")
	if err != nil {
		t.Fatal(err)
	}
	if encoded == "" || encoded == "p@ssw0rd" {
		t.Fatal("ciphertext should differ from plaintext")
	}
	plain, err := cipher.Decrypt(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "p@ssw0rd" {
		t.Fatalf("got %q", plain)
	}
}

func TestDecryptWithWrongKeyFails(t *testing.T) {
	first, _ := NewCipher("key-one")
	second, _ := NewCipher("key-two")
	encoded, err := first.Encrypt("secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Decrypt(encoded); err == nil {
		t.Fatal("wrong key should fail")
	}
}

func TestEmptyValue(t *testing.T) {
	cipher, _ := NewCipher("key")
	encoded, err := cipher.Encrypt("")
	if err != nil || encoded != "" {
		t.Fatalf("empty encrypt: %q %v", encoded, err)
	}
	plain, err := cipher.Decrypt("")
	if err != nil || plain != "" {
		t.Fatalf("empty decrypt: %q %v", plain, err)
	}
}