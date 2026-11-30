package lexicon

// Pinned AI bot list and text-and-data-mining words for rule I1 (specs/rules/I1-ai-bot-preferences.md, I1-1, I1-5, I1-8).
// Tokens as their operators document them for robots.txt. Update the version date with every change.

// AIBotsVersion is printed in the report (I1-8).
const AIBotsVersion = "2026-11-28"

// BotPurpose groups bots by what they fetch for.
type BotPurpose string

const (
	BotTraining BotPurpose = "training" // collect content to train models
	BotAISearch BotPurpose = "ai_search"
	BotAgent    BotPurpose = "agent"  // fetch one page for one user request
	BotSearch   BotPurpose = "search" // classic search engines, for comparison only
)

// AIBot is one crawler token with its operator.
type AIBot struct {
	Token    string
	Operator string
	Purpose  BotPurpose
}

// AIBots is the pinned list, grouped by purpose, in display order.
var AIBots = []AIBot{
	{"GPTBot", "OpenAI", BotTraining},
	{"ClaudeBot", "Anthropic", BotTraining},
	{"Google-Extended", "Google", BotTraining},
	{"Applebot-Extended", "Apple", BotTraining},
	{"CCBot", "Common Crawl", BotTraining},
	{"meta-externalagent", "Meta", BotTraining},
	{"Bytespider", "ByteDance", BotTraining},
	{"Amazonbot", "Amazon", BotTraining},

	{"OAI-SearchBot", "OpenAI", BotAISearch},
	{"Claude-SearchBot", "Anthropic", BotAISearch},
	{"PerplexityBot", "Perplexity", BotAISearch},

	{"ChatGPT-User", "OpenAI", BotAgent},
	{"Claude-User", "Anthropic", BotAgent},
	{"Perplexity-User", "Perplexity", BotAgent},
	{"MistralAI-User", "Mistral", BotAgent},

	{"Googlebot", "Google", BotSearch},
	{"Bingbot", "Microsoft", BotSearch},
}

// TDMWords name text and data mining or AI training in terms and legal notices (I1-5), lowercase, de and en.
var TDMWords = []string{
	"text und data mining", "text- und data-mining", "text-und-data-mining", "text and data mining",
	"text- and data-mining", "data mining", "§ 44b urhg", "§44b urhg", "art. 4 abs. 3", "article 4(3)",
	"nutzungsvorbehalt", "ki-training", "training von ki", "training künstlicher intelligenz",
	"künstliche intelligenz", "machine learning", "maschinelles lernen", "ai training", "training of ai",
	"artificial intelligence", "large language model",
}

// ReserveWords make a TDM sentence a reservation (I1-5): without one the sentence is only a candidate.
var ReserveWords = []string{
	"vorbehalten", "behalten uns", "behält sich", "untersagt", "nicht gestattet", "nicht erlaubt", "verboten",
	"widersprechen", "ausdrücklich ausgeschlossen", "reserve", "reserved", "prohibit", "not permitted",
	"not allowed", "opt out", "opt-out", "expressly excluded",
}
