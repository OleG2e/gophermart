package types

type PasswordForm struct {
	Password PasswordPlain `json:"password"`
}

type LoginForm struct {
	Login Login `json:"login"`
	PasswordForm
}

type RegisterForm struct {
	Login Login `json:"login"`
	PasswordForm
}
