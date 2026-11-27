package model

import (
	"context"
	"errors"

	"github.com/SuperMind/supermind/common"
	"gorm.io/gorm"
)

type cacheQuotaResult int

const (
	cacheQuotaInsufficient cacheQuotaResult = iota
	cacheQuotaOK
	cacheQuotaMiss
)

const userQuotaDeltaScript = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[2])
  or tonumber(redis.call('HGET', KEYS[1], 'CacheSchema') or '0') ~= tonumber(ARGV[3])
  or redis.call('HEXISTS', KEYS[1], 'Quota') == 0 then
  return -1
end
redis.call('HINCRBY', KEYS[1], 'Quota', ARGV[1])
return 1`

func quotaResultFromLua(result int, err error) (cacheQuotaResult, error) {
	if err != nil {
		return cacheQuotaMiss, err
	}
	switch result {
	case 1:
		return cacheQuotaOK, nil
	case 0:
		return cacheQuotaInsufficient, nil
	default:
		return cacheQuotaMiss, nil
	}
}

func cacheApplyUserQuotaDelta(userID int, delta int64) (cacheQuotaResult, error) {
	result, err := common.RDB.Eval(context.Background(), userQuotaDeltaScript,
		[]string{getUserCacheKey(userID)}, delta, userID, userCacheSchemaVersion).Int()
	return quotaResultFromLua(result, err)
}

// MySQL may count changed rather than matched rows; a no-op need not change a row.
func quotaUpdateError(result *gorm.DB, nonzeroDelta bool) error {
	if result.Error == nil && nonzeroDelta && result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

// Invalidate instead of applying a delta: a concurrent cache fill may already
// include this commit. Cache errors must never prompt a second SQL adjustment.
func invalidateCommittedUserQuota(id int) {
	if err := invalidateUserCache(id); err != nil {
		common.SysLog(common.LogText("failed to invalidate committed user quota cache: %s", err.Error()))
	}
}

func invalidateCommittedTokenQuota(key string) {
	if common.RedisEnabled && key != "" {
		if err := common.RedisDelKey(getTokenCacheKey(key)); err != nil {
			common.SysLog(common.LogText("failed to invalidate committed token quota cache: %s", err.Error()))
		}
	}
}

// A failed predicate on an existing row means insufficient funds. Distinguish
// that from a deleted account/token without reading the balance before writing.
func quotaReservationError(result *gorm.DB, model any, id int) error {
	if result.Error != nil || result.RowsAffected != 0 {
		return result.Error
	}
	return DB.Model(model).Where("id = ?", id).Select("id").Take(&id).Error
}

// TryReserveUserQuota atomically checks and deducts a user's wallet quota.
func TryReserveUserQuota(id int, quota int) (bool, error) {
	if quota < 0 {
		return false, errors.New("quota cannot be negative")
	}
	if quota == 0 {
		return true, nil
	}
	result := DB.Model(&User{}).
		Where("id = ? AND quota >= ?", id, quota).
		Update("quota", gorm.Expr("quota - ?", quota))
	if result.Error != nil || result.RowsAffected != 1 {
		return false, quotaReservationError(result, &User{}, id)
	}
	invalidateCommittedUserQuota(id)
	return true, nil
}

// TryReserveTokenQuota atomically checks and deducts a token quota. Unlimited
// tokens skip the balance check but still update remain/used accounting.
func TryReserveTokenQuota(id int, key string, quota int, unlimited bool) (bool, error) {
	if quota < 0 {
		return false, errors.New("quota cannot be negative")
	}
	if quota == 0 {
		return true, nil
	}
	if unlimited {
		err := DecreaseTokenQuota(id, key, quota)
		return err == nil, err
	}
	result := DB.Model(&Token{}).
		Where("id = ? AND remain_quota >= ?", id, quota).
		Updates(map[string]any{
			"remain_quota":  gorm.Expr("remain_quota - ?", quota),
			"used_quota":    gorm.Expr("used_quota + ?", quota),
			"accessed_time": common.GetTimestamp(),
		})
	if result.Error != nil || result.RowsAffected != 1 {
		return false, quotaReservationError(result, &Token{}, id)
	}
	invalidateCommittedTokenQuota(key)
	return true, nil
}
