package model

import "slices"

// GetMissingModels returns model names that are referenced in the system
func GetMissingModels() ([]string, error) {
	// Get the distinct enabled models.
	models := GetEnabledModels()
	if len(models) == 0 {
		return []string{}, nil
	}

	// Fetch model names that already have metadata.
	var existing []string
	if err := DB.Model(&Model{}).Where("model_name IN ?", models).Pluck("model_name", &existing).Error; err != nil {
		return nil, err
	}

	existingSet := make(map[string]struct{}, len(existing))
	for _, e := range existing {
		existingSet[e] = struct{}{}
	}

	// Collect models with missing metadata.
	var missing []string
	for _, name := range models {
		if _, ok := existingSet[name]; !ok {
			missing = append(missing, name)
		}
	}
	return missing, nil
}

// GetModelsWithoutMetadata returns, sorted, the enabled model names that no
// metadata record describes, by exact name or by a name rule. The public
// catalog resolves metadata the same way (resolveModelMetadata), so these are
// the models it lists without a description, vendor or icon of their own.
func GetModelsWithoutMetadata() ([]string, error) {
	var names []string
	if err := DB.Table("abilities").Where("enabled = ?", true).Distinct("model").Pluck("model", &names).Error; err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return []string{}, nil
	}
	// Name and rule are all resolveModelMetadata reads.
	var records []Model
	if err := DB.Select("id", "model_name", "name_rule").Find(&records).Error; err != nil {
		return nil, err
	}
	resolved := resolveModelMetadata(records, names)
	missing := make([]string, 0)
	for _, name := range names {
		if _, ok := resolved[name]; !ok {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	return missing, nil
}
