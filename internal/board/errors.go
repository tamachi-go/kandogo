package board

// ConfigError 機器の設定に失敗したときの、失敗した操作と machine が返したエラー
//
// 失敗するのはピンや周期などの指定が不正なときだけで、再試行しても直らない
type ConfigError struct {
	// Op 失敗した操作（"pwm configure" など）
	Op  string
	Err error
}

// Error Op と Err を 1 行で返す
func (e *ConfigError) Error() string {
	return e.Op + ": " + e.Err.Error()
}

// Unwrap machine が返したエラーを返す
func (e *ConfigError) Unwrap() error {
	return e.Err
}
