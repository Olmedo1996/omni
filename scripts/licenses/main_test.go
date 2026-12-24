package main

import "testing"

func TestDetect(t *testing.T) {
	cases := map[string]string{
		"MIT License\n\nPermission is hereby granted, free of charge, to any person ... The above copyright notice and this permission notice shall be included in all copies": "MIT",
		"Apache License\n Version 2.0, January 2004":                                                                             "Apache-2.0",
		"Redistribution and use in source and binary forms ... Neither the name of Google Inc. nor":                              "BSD-3-Clause",
		"Redistribution and use in source and binary forms, with or without modification":                                        "BSD-2-Clause",
		"Mozilla Public License Version 2.0 ... GNU Affero General Public License":                                               "MPL-2.0",
		"GNU AFFERO GENERAL PUBLIC LICENSE Version 3":                                                                            "AGPL-3.0",
		"GNU GENERAL PUBLIC LICENSE Version 2":                                                                                   "GPL",
		"Permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted": "ISC",
		"All rights reserved.": "",
	}
	for text, want := range cases {
		if got := Detect(text); got != want {
			t.Errorf("Detect(%.40q) = %q, want %q", text, got, want)
		}
	}
}

func TestAllowedExpr(t *testing.T) {
	allow := map[string]bool{"MIT": true, "Apache-2.0": true}
	cases := map[string]bool{
		"MIT":                   true,
		"(MIT OR CC0-1.0)":      true,
		"GPL-3.0 OR Apache-2.0": true,
		"MIT AND Apache-2.0":    true,
		"MIT AND GPL-3.0":       false,
		"AGPL-3.0":              false,
		"":                      false,
		"Custom: LICENSE.md":    false,
	}
	for expr, want := range cases {
		if got := allowedExpr(expr, allow); got != want {
			t.Errorf("allowedExpr(%q) = %v, want %v", expr, got, want)
		}
	}
}
