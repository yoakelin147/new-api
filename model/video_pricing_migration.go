package model

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Multiple nodes lock the same legacy option before converting it. Existing
// expressions win, and in-flight tasks retain their own private snapshots.
func migrateVideoPricingOptions() error {
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[billing_setting.VideoTokenPricingOptionKey]
	common.OptionMapRWMutex.RUnlock()
	configs, err := billing_setting.ParseVideoTokenPricingJSON(raw)
	if err != nil {
		return err
	}
	if len(configs) == 0 {
		return nil
	}
	keys := []any{billing_setting.VideoTokenPricingOptionKey, "billing_setting.billing_mode", "billing_setting.billing_expr"}
	filter := clause.IN{Column: clause.Column{Name: "key"}, Values: keys}
	err = DB.Transaction(func(tx *gorm.DB) error {
		var options []Option
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(filter).Find(&options).Error; err != nil {
			return err
		}
		values := map[string]string{}
		for _, option := range options {
			values[option.Key] = option.Value
		}
		configs, err := billing_setting.ParseVideoTokenPricingJSON(values[billing_setting.VideoTokenPricingOptionKey])
		if err != nil {
			return err
		}
		if len(configs) == 0 {
			return nil
		}
		modes, expressions := map[string]string{}, map[string]string{}
		if value := values["billing_setting.billing_mode"]; value != "" {
			if err := common.UnmarshalJsonStr(value, &modes); err != nil {
				return err
			}
		}
		if value := values["billing_setting.billing_expr"]; value != "" {
			if err := common.UnmarshalJsonStr(value, &expressions); err != nil {
				return err
			}
		}
		if modes == nil {
			modes = map[string]string{}
		}
		if expressions == nil {
			expressions = map[string]string{}
		}
		for name, config := range configs {
			if _, exists := modes[name]; exists {
				continue
			}
			if _, exists := expressions[name]; exists {
				continue
			}
			expression := billing_setting.VideoPricingExpression(config)
			if err := billing_setting.SmokeTestExpr(expression); err != nil {
				return err
			}
			modes[name] = billing_setting.BillingModeTieredExpr
			expressions[name] = expression
		}
		modesData, err := common.Marshal(modes)
		if err != nil {
			return err
		}
		exprsData, err := common.Marshal(expressions)
		if err != nil {
			return err
		}
		for key, value := range map[string]string{"billing_setting.billing_mode": string(modesData), "billing_setting.billing_expr": string(exprsData), billing_setting.VideoTokenPricingOptionKey: "{}"} {
			option := Option{Key: key}
			if err := tx.FirstOrCreate(&option, Option{Key: key}).Error; err != nil {
				return err
			}
			if err := tx.Model(&option).Update("value", value).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	var options []Option
	if err := DB.Where(filter).Find(&options).Error; err != nil {
		return err
	}
	for _, option := range options {
		if err := updateOptionMap(option.Key, option.Value); err != nil {
			return err
		}
	}
	return nil
}
