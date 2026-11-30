package core

// TimeMatchAppointmentVenueKind distinguishes a supplied destination from a
// request to create a video call on the owned organizer calendar event.
type TimeMatchAppointmentVenueKind uint8

const (
	// TimeMatchVenueSupplied carries the organizer's own address or link.
	TimeMatchVenueSupplied TimeMatchAppointmentVenueKind = iota
	// TimeMatchVenueAutomaticVideo asks the provider to create a video call.
	TimeMatchVenueAutomaticVideo
)

// Validate rejects kinds outside the closed domain.
func (k TimeMatchAppointmentVenueKind) Validate() error {
	switch k {
	case TimeMatchVenueSupplied, TimeMatchVenueAutomaticVideo:
		return nil
	default:
		return ErrTimeMatchContract
	}
}

// OffWireEnum declares the kind as an off-wire closed enum.
func (TimeMatchAppointmentVenueKind) OffWireEnum() {}

var (
	_ Validatable = TimeMatchVenueSupplied
	_ OffWireEnum = TimeMatchVenueSupplied
)

// IsValid reports whether k is in the closed domain.
func (k TimeMatchAppointmentVenueKind) IsValid() bool { return k.Validate() == nil }

// String returns the diagnostic name of k.
func (k TimeMatchAppointmentVenueKind) String() string {
	switch k {
	case TimeMatchVenueSupplied:
		return "supplied"
	case TimeMatchVenueAutomaticVideo:
		return "automatic-video"
	default:
		return UnknownEnumDiagnostic
	}
}
