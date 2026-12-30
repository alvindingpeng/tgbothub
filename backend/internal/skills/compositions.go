package skills

import "slices"

type Composition struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	NameEn        string   `json:"name_en"`
	Description   string   `json:"description"`
	DescriptionEn string   `json:"description_en"`
	Skills        []string `json:"skills"`
}

var compositions = []Composition{
	{ID: "community-safety", Name: "社区安全", NameEn: "Community safety", Description: "组合垃圾消息、刷屏、入群验证、警告和内容过滤。", DescriptionEn: "Combine spam, flood, join verification, warnings and content filtering.", Skills: []string{"anti-spam", "anti-flood", "captcha", "warn-system", "content-filter"}},
	{ID: "member-onboarding", Name: "新成员引导", NameEn: "Member onboarding", Description: "按入群验证、确认群规、发送欢迎语的顺序引导成员。", DescriptionEn: "Guide members through verification, rules confirmation and welcome in order.", Skills: []string{"captcha", "rules", "welcome"}},
	{ID: "community-engagement", Name: "社区互动", NameEn: "Community engagement", Description: "组合自动回复、投票、签到和抽奖。", DescriptionEn: "Combine auto replies, polls, check-ins and lotteries.", Skills: []string{"auto-reply", "polls", "checkin", "lottery"}},
}

func Compositions() []Composition {
	result := make([]Composition, len(compositions))
	for i, composition := range compositions {
		result[i] = composition
		result[i].Skills = slices.Clone(composition.Skills)
	}
	return result
}

func FindComposition(id string) (Composition, bool) {
	for _, composition := range compositions {
		if composition.ID == id {
			result := composition
			result.Skills = slices.Clone(composition.Skills)
			return result, true
		}
	}
	return Composition{}, false
}
