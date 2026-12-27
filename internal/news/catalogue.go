package news

// entry is a source of the built-in list.
type entry struct {
	ID, Name, Topic, Language string
	url                       string
	byDefault                 bool
}

// catalogue is the built-in list. Each address answered with recent news on
// 2026-12-27.
var catalogue = []entry{
	{"franceinfo", "franceinfo", "general", "fr", "https://www.franceinfo.fr/titres.rss", true},
	{"lemonde", "Le Monde", "general", "fr", "https://www.lemonde.fr/rss/une.xml", true},
	{"20minutes", "20 Minutes", "general", "fr", "https://www.20minutes.fr/feeds/rss-une.xml", true},
	{"lefigaro", "Le Figaro", "general", "fr", "https://www.lefigaro.fr/rss/figaro_actualites.xml", false},
	{"ouestfrance", "Ouest-France", "general", "fr", "https://www.ouest-france.fr/rss/une", false},
	{"liberation", "Libération", "general", "fr", "https://www.liberation.fr/arc/outboundfeeds/rss-all/collection/accueil-une/?outputType=xml", false},
	{"france24", "France 24", "world", "fr", "https://www.france24.com/fr/rss", true},
	{"rfi", "RFI", "world", "fr", "https://www.rfi.fr/fr/rss", false},
	{"courrier", "Courrier international", "world", "fr", "https://www.courrierinternational.com/feed/all/rss.xml", false},
	{"bbc", "BBC News", "world", "en", "https://feeds.bbci.co.uk/news/world/rss.xml", false},
	{"numerama", "Numerama", "tech", "fr", "https://www.numerama.com/feed/", true},
	{"frandroid", "Frandroid", "tech", "fr", "https://www.frandroid.com/feed", false},
	{"next", "Next", "tech", "fr", "https://next.ink/feed/", false},
	{"theverge", "The Verge", "tech", "en", "https://www.theverge.com/rss/index.xml", false},
	{"gamekult", "Gamekult", "games", "fr", "https://www.gamekult.com/feed.xml", false},
	{"jeuxvideo", "Jeuxvideo.com", "games", "fr", "https://www.jeuxvideo.com/rss/rss.xml", false},
	{"actugaming", "ActuGaming", "games", "fr", "https://www.actugaming.net/feed/", false},
	{"lequipe", "L’Équipe", "sport", "fr", "https://dwh.lequipe.fr/api/edito/rss?path=/", false},
	{"rmcsport", "RMC Sport", "sport", "fr", "https://rmcsport.bfmtv.com/rss/fil-sport/", false},
	{"bbcsport", "BBC Sport", "sport", "en", "https://feeds.bbci.co.uk/sport/rss.xml", false},
	{"futura", "Futura", "science", "fr", "https://www.futura-sciences.com/rss/actualites.xml", true},
	{"sciencesetavenir", "Sciences et Avenir", "science", "fr", "https://www.sciencesetavenir.fr/rss.xml", false},
	{"pourlascience", "Pour la Science", "science", "fr", "https://www.pourlascience.fr/rss.xml", false},
	{"cnrs", "CNRS Le journal", "science", "fr", "https://lejournal.cnrs.fr/rss", false},
	{"telerama", "Télérama", "culture", "fr", "https://www.telerama.fr/rss/une.xml", false},
	{"allocine", "AlloCiné", "culture", "fr", "https://www.allocine.fr/rss/news.xml", false},
	{"franceculture", "France Culture", "culture", "fr", "https://www.radiofrance.fr/franceculture/rss", false},
}
