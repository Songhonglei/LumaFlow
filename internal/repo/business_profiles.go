package repo

import (
	"errors"
	"strconv"
	"time"

	"agentflow/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var ErrCurrentPassword = errors.New("当前密码不正确")
var ErrBusinessWorkspaceOwned = errors.New("请先移交该账号负责的空间")

func (r *UsersRepo) BusinessProfile(id int64) (domain.BusinessUserProfile, error) {
	profile := domain.BusinessUserProfile{UserID: id}
	err := r.DB.First(&profile, "user_id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return profile, err
}

func (r *UsersRepo) BusinessProfiles(ids []int64) (map[int64]domain.BusinessUserProfile, error) {
	out := map[int64]domain.BusinessUserProfile{}
	if len(ids) == 0 {
		return out, nil
	}
	var profiles []domain.BusinessUserProfile
	if err := r.DB.Where("user_id IN ?", ids).Find(&profiles).Error; err != nil {
		return nil, err
	}
	for _, profile := range profiles {
		out[profile.UserID] = profile
	}
	return out, nil
}

func (r *UsersRepo) BusinessAccountEnabled(id int64) bool {
	profile, err := r.BusinessProfile(id)
	return id > 0 && err == nil && !profile.Disabled
}

func (r *UsersRepo) SaveBusinessProfile(profile domain.BusinessUserProfile, actor int64) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := upsert(tx, "business_user_profiles", map[string]any{"user_id": profile.UserID,
			"display_name": profile.DisplayName, "email": profile.Email, "avatar": profile.Avatar}); err != nil {
			return err
		}
		return tx.Create(&domain.BusinessAuditEvent{ActorID: actor, Target: strconv.FormatInt(profile.UserID, 10), Action: "user.profile"}).Error
	})
}

func (r *UsersRepo) SaveBusinessDirectoryContact(id, actor int64, email, mobile string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := upsert(tx, "business_user_profiles", map[string]any{
			"user_id": id, "work_email": email, "work_mobile": mobile,
		}); err != nil {
			return err
		}
		return tx.Create(&domain.BusinessAuditEvent{ActorID: actor, Target: strconv.FormatInt(id, 10), Action: "user.directory"}).Error
	})
}

func (r *UsersRepo) HasLocalPassword(id int64) bool {
	var count int64
	return r.DB.Model(&localAccountRow{}).Where("user_id = ?", id).Count(&count).Error == nil && count > 0
}

func (r *UsersRepo) ChangeBusinessPassword(id, actor int64, current, next string) error {
	if len(next) < MinPasswordLength || len(next) > MaxPasswordLength {
		return errPasswordLength
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row localAccountRow
		if err := r.locking(tx).Where("user_id = ?", id).Take(&row).Error; err != nil {
			return err
		}
		if actor == id && bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(current)) != nil {
			return ErrCurrentPassword
		}
		if err := tx.Model(&row).Update("password_hash", string(hash)).Error; err != nil {
			return err
		}
		return recordBusinessCredentialChange(tx, id, actor, "user.password", nil)
	})
}

func (r *UsersRepo) SetBusinessAccountStatus(id, actor int64, disabled bool) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.lockBusinessAdminChange(tx, id, actor, false); err != nil {
			return err
		}
		if disabled {
			var count int64
			if err := tx.Model(&projectRow{}).Where("owner_user_id = ?", id).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return ErrBusinessWorkspaceOwned
			}
		}
		return recordBusinessCredentialChange(tx, id, actor, "user.status", &disabled)
	})
}

func recordBusinessCredentialChange(tx *gorm.DB, id, actor int64, action string, disabled *bool) error {
	now := time.Now().UTC().Truncate(time.Millisecond)
	fields := map[string]any{"user_id": id, "session_from": now}
	detail := ""
	if disabled != nil {
		fields["disabled"] = *disabled
		detail = strconv.FormatBool(*disabled)
	}
	if err := upsert(tx, "business_user_profiles", fields); err != nil {
		return err
	}
	if err := tx.Model(&apiTokenRow{}).Where("user_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error; err != nil {
		return err
	}
	return tx.Create(&domain.BusinessAuditEvent{ActorID: actor, Target: strconv.FormatInt(id, 10), Action: action, Detail: detail}).Error
}

func (r *UsersRepo) SetBusinessPlatformRole(id, actor int64, role string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := r.lockBusinessAdminChange(tx, id, actor, true); err != nil {
			return err
		}
		if role == "user" {
			role = ""
		}
		if err := tx.Model(&userRow{}).Where("id = ?", id).Update("platform_role", role).Error; err != nil {
			return err
		}
		return tx.Create(&domain.BusinessAuditEvent{ActorID: actor, Target: strconv.FormatInt(id, 10), Action: "user.role", Detail: role}).Error
	})
}

// Changes to roles and account availability lock both accounts in the same order.
func (r *UsersRepo) lockBusinessAdminChange(tx *gorm.DB, id, actor int64, superOnly bool) error {
	var rows []userRow
	if err := r.locking(tx).Select("id", "login_name", "platform_role").
		Where("id IN ?", []int64{id, actor}).Order("id").Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) != 2 {
		return ErrBusinessRevision
	}
	scoped := UsersRepo{deps: &deps{DB: tx}}
	for _, row := range rows {
		if row.ID == id && IsBusinessSuperAdmin(row.LoginName) {
			return ErrBusinessRevision
		}
	}
	for _, row := range rows {
		if row.ID == actor && (!superOnly || IsBusinessSuperAdmin(row.LoginName)) && (row.PlatformRole == domain.PlatformRoleAdmin || IsAllowlistedPlatformAdmin(row.LoginName)) &&
			scoped.BusinessAccountEnabled(actor) {
			return nil
		}
	}
	return ErrBusinessRevision
}
