package controller

import (
	"errors"
	"fmt"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/i18n"
	"github.com/SuperMind/supermind/middleware"
	"github.com/SuperMind/supermind/model"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relaykit/types"

	"github.com/gin-gonic/gin"
)

func Playground(c *gin.Context) {
	var newAPIError *types.SuperMindError

	defer func() {
		if newAPIError != nil {
			c.JSON(newAPIError.StatusCode, gin.H{
				"error": newAPIError.ToOpenAIError(common.UpstreamAddresses(c)...),
			})
		}
	}()

	useAccessToken := c.GetBool("use_access_token")
	if useAccessToken {
		newAPIError = types.NewError(errors.New(i18n.T(c, i18n.MsgRelayAccessTokenUnsupported)), types.ErrorCodeAccessDenied, types.ErrOptionWithSkipRetry())
		return
	}

	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatOpenAI, nil, nil)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		return
	}

	userId := c.GetInt("id")

	// Write user context to ensure acceptUnsetRatio is available
	userCache, err := model.GetUserCache(userId)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeQueryDataError, types.ErrOptionWithSkipRetry())
		return
	}
	userCache.WriteContext(c)

	// The signed-in owner may see the account balance in a refusal.
	tempToken := &model.Token{
		UserId:              userId,
		Name:                fmt.Sprintf("playground-%s", relayInfo.UsingGroup),
		Group:               relayInfo.UsingGroup,
		AllowUserQuotaQuery: true,
	}
	_ = middleware.SetupContextForToken(c, tempToken)

	Relay(c, types.RelayFormatOpenAI)
}
