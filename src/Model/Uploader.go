package Model

import "github.com/jinzhu/gorm"

type Privilege int

const (
	Banned    Privilege = -1
	Normal    Privilege = 0
	Validator Privilege = 10
	Moderator Privilege = 50
	SiteAdmin Privilege = 100
)

func (p Privilege) String() string {
	switch p {
	case Banned:
		return "Banned"
	case Normal:
		return "Normal"
	case Validator:
		return "Validator"
	case Moderator:
		return "Moderator"
	case SiteAdmin:
		return "SiteAdmin"
	default:
		return "Unknown"
	}
}

type Uploader struct {
	gorm.Model
	Developer
	Validated bool
	//Username    string
	Password    string `xml:"-" json:"-"`
	Description string `gorm:"type:text"`
	Privilege   Privilege
	Packages    []Package `xml:">Package,omitempty" json:",omitempty"`
}
