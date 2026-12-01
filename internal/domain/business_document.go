package domain

// BusinessDocument preserves the uploaded original for a specific submission.
type BusinessDocument struct {
	RunID     string `json:"-" gorm:"size:64;primaryKey"`
	Attempt   int    `json:"attempt" gorm:"primaryKey;autoIncrement:false"`
	FieldKey  string `json:"fieldKey" gorm:"size:40;primaryKey"`
	Name      string `json:"name" gorm:"size:160;not null"`
	Size      int    `json:"size" gorm:"not null"`
	SHA256    string `json:"sha256" gorm:"size:64;not null"`
	MediaType string `json:"mediaType" gorm:"size:100;not null"`
	Data      []byte `json:"-" gorm:"type:mediumblob;not null"`
}
