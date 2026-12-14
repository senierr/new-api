package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
)

// GetEnabledDoubaoChannels 返回指定分组下启用中的 doubao 任务插件渠道。
// 素材接口只允许转发到这些渠道，不参与其他渠道或其他模型的流量。
func GetEnabledDoubaoChannels(group string) ([]*Channel, error) {
	var channels []*Channel
	query := DB.Where("status = ? AND type = ?", common.ChannelStatusEnabled, constant.ChannelTypeTaskPlugin)
	query = ApplyChannelGroupFilter(query, group)
	if err := query.Order("priority DESC, id ASC").Find(&channels).Error; err != nil {
		return nil, err
	}
	matched := make([]*Channel, 0, len(channels))
	for _, channel := range channels {
		if strings.EqualFold(strings.TrimSpace(channel.GetSetting().TaskPluginKey), "doubao") {
			matched = append(matched, channel)
		}
	}
	return matched, nil
}
