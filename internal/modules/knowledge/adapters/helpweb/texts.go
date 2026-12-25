package helpweb

// texts are the words of the public pages, in the company's language (es or en).
var texts = map[string]map[string]string{
	"es": {
		"search":          "Buscar en el centro de ayuda",
		"search_button":   "Buscar",
		"search_title":    "Resultados para «%s»",
		"no_results":      "No encontramos artículos para esa búsqueda. Prueba con otras palabras.",
		"empty_query":     "Escribe qué estás buscando.",
		"categories":      "Categorías",
		"popular":         "Lo más leído",
		"others":          "Otros artículos",
		"articles":        "artículos",
		"article":         "artículo",
		"see_all":         "Ver todos",
		"home":            "Inicio",
		"related":         "Artículos relacionados",
		"updated":         "Actualizado el",
		"helpful":         "¿Te sirvió este artículo?",
		"yes":             "Sí",
		"no":              "No",
		"thanks":          "¡Gracias por tu respuesta!",
		"contact":         "¿No encuentras lo que buscas?",
		"write_us":        "Escríbenos",
		"website":         "Ir al sitio",
		"not_found":       "No encontramos esta página",
		"not_found_text":  "Puede que el artículo se haya movido o ya no esté publicado.",
		"busy":            "Demasiadas solicitudes",
		"busy_text":       "Espera un momento y vuelve a intentarlo.",
		"unavailable":     "El centro de ayuda no está disponible",
		"unavailable_txt": "Prueba de nuevo en unos minutos.",
		"bad_vote":        "No pudimos guardar tu respuesta. Recarga el artículo y prueba otra vez.",
		"empty_center":    "Todavía no hay artículos publicados.",
		"faq":             "Pregunta frecuente",
		"articles_title":  "Artículos",
		"vote_failed":     "No se guardó tu respuesta",
		"skip":            "Ir al contenido",
	},
	"en": {
		"search":          "Search the help center",
		"search_button":   "Search",
		"search_title":    "Results for “%s”",
		"no_results":      "No articles match that search. Try other words.",
		"empty_query":     "Type what you are looking for.",
		"categories":      "Categories",
		"popular":         "Most read",
		"others":          "Other articles",
		"articles":        "articles",
		"article":         "article",
		"see_all":         "See all",
		"home":            "Home",
		"related":         "Related articles",
		"updated":         "Updated on",
		"helpful":         "Was this article helpful?",
		"yes":             "Yes",
		"no":              "No",
		"thanks":          "Thanks for your feedback!",
		"contact":         "Can't find what you need?",
		"write_us":        "Write to us",
		"website":         "Go to the site",
		"not_found":       "We couldn't find this page",
		"not_found_text":  "The article may have moved or is no longer published.",
		"busy":            "Too many requests",
		"busy_text":       "Wait a moment and try again.",
		"unavailable":     "The help center is not available",
		"unavailable_txt": "Try again in a few minutes.",
		"bad_vote":        "We couldn't save your answer. Reload the article and try again.",
		"empty_center":    "There are no published articles yet.",
		"faq":             "Frequently asked question",
		"articles_title":  "Articles",
		"vote_failed":     "Your answer was not saved",
		"skip":            "Skip to content",
	},
}

func lang(locale string) string {
	if _, ok := texts[locale]; ok {
		return locale
	}
	return "es"
}

// t is the text of key in locale.
func t(locale, key string) string { return texts[lang(locale)][key] }
