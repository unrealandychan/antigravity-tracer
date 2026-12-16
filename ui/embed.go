// SPDX-License-Identifier: Apache-2.0

package ui

import _ "embed"

//go:embed index.html
var IndexHTML []byte

//go:embed styles.css
var StylesCSS []byte

//go:embed app.js
var AppJS []byte

//go:embed logo.svg
var LogoSVG []byte
