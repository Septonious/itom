package org.itom.preview
import org.junit.Assert.*
import org.junit.Test

class ActionFeedbackTest {
    @Test fun emptyAndInvalidAreDistinct() {
        assertEquals(ActionFeedback.EmptyClipboard,classifyImport(null))
        assertEquals(ActionFeedback.EmptyClipboard,classifyImport(" \n\t "))
        assertEquals(ActionFeedback.InvalidLink,classifyImport("https://example.org"))
        assertEquals(ActionFeedback.InvalidLink,classifyImport("itom:"))
        assertEquals(ActionFeedback.InvalidLink,classifyImport("itom://"))
        assertEquals(ActionFeedback.InvalidLink,classifyImport("itom://a b"))
        assertEquals(ActionFeedback.InvalidLink,classifyImport("itom:"+"a".repeat(65532)))
    }
    @Test fun plausibleLinkNeverReportsSuccess() {
        assertEquals(ActionFeedback.ImportUnavailable,classifyImport(" itom://opaque-example "))
        assertEquals(ActionFeedback.ImportUnavailable,classifyImport("ITOM:opaque-example"))
        assertTrue(ActionFeedback.ImportUnavailable.error)
        assertFalse(ActionFeedback.Copied.error)
    }
}
