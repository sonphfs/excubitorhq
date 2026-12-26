// SPDX-License-Identifier: Apache-2.0

package httpapi

// Permissions lets the tests compare the code with the spec.
var Permissions = permissions

// CSRFToken lets the tests use a session that they have made themselves.
var CSRFToken = csrfToken

// ChangesNothing holds the operations that leave no audit record.
var ChangesNothing = changesNothing
