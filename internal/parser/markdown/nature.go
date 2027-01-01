/*
 * Copyright (c) 2026-2027 Holger de Carne
 * SPDX-License-Identifier: Apache-2.0
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package markdown

import "github.com/yuin/goldmark/ast"

type Nature string

const (
	NatureGeneric      Nature = "generic"
	NatureObsidian     Nature = "obsidian"
	NatureSilverBullet Nature = "silverbullet"
)

func (nature Nature) DefaultExcludes() []string {
	switch nature {
	case NatureObsidian:
		return obsidianDefaultExcludes
	case NatureSilverBullet:
		return silverbulletDefaultExcludes
	default:
		return []string{}
	}
}

func (nature Nature) IsMetaFCB(fcb *ast.FencedCodeBlock, source []byte) bool {
	switch nature {
	case NatureObsidian:
		return false
	case NatureSilverBullet:
		return silverbulletIsMetaFCB(fcb, source)
	default:
		return false
	}
}
