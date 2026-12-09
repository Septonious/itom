package mailstream

// Admission is a hint, not a reservation. The existing actual queue and
// writer checks still govern publication, including all grant and debt bounds.
func rc35UrgentWriterAvailable(queued,used,capacity int,empty bool)bool {
 return queued==0 && used<capacity && (!empty||used==0)
}
