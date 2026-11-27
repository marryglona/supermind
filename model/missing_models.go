package model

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
