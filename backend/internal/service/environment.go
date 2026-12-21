package service

import (
	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
)

// DecryptEnvironment 解密环境中的 Nacos 密码与 AccessToken。
func DecryptEnvironment(env domain.Environment, cipher *security.Cipher) (domain.Environment, error) {
	if cipher == nil {
		return env, nil
	}
	password, err := cipher.Decrypt(env.PasswordCipher)
	if err != nil {
		return env, err
	}
	token, err := cipher.Decrypt(env.AccessTokenCipher)
	if err != nil {
		return env, err
	}
	env.Password = password
	env.AccessToken = token
	return env, nil
}

// LoadDecryptedEnvironment 读取环境并解密其中的 Nacos 凭据。
func LoadDecryptedEnvironment(store *repository.Store, cipher *security.Cipher, id int64) (domain.Environment, error) {
	env, err := store.GetEnvironment(id)
	if err != nil {
		return domain.Environment{}, err
	}
	return DecryptEnvironment(env, cipher)
}
