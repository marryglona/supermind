package controller

import (
	"net/http"
	"strconv"

	"github.com/SuperMind/supermind/model"

	"github.com/gin-gonic/gin"
)

// GetMissingModels returns the list of model names that are referenced by channels
// but do not have corresponding records in the models meta table.
// This helps administrators quickly discover models that need configuration.
//
// With match_rules=true a model also counts as configured when a name rule
// describes it, as the public catalog resolves metadata.
func GetMissingModels(c *gin.Context) {
	find := model.GetMissingModels
	if matchRules, _ := strconv.ParseBool(c.Query("match_rules")); matchRules {
		find = model.GetModelsWithoutMetadata
	}
	missing, err := find()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    missing,
	})
}
