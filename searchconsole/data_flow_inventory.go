package searchconsole

// Every production struct declares one data-flow role, and the witnesses
// below bind each declaration to its role at compile time.
type protocolFact interface{ searchProtocolFact() }
type sealedProjection interface{ searchSealedProjection() }
type capabilityWrapper interface{ searchCapability() }
type internalFlow interface{ searchInternalFlow() }

func (Property) searchProtocolFact()           {}
func (PageURL) searchProtocolFact()            {}
func (QueryText) searchProtocolFact()          {}
func (Dimensions) searchProtocolFact()         {}
func (DateRange) searchProtocolFact()          {}
func (ExactFilters) searchProtocolFact()       {}
func (PageWindow) searchProtocolFact()         {}
func (QueryRequest) searchProtocolFact()       {}
func (SiteRequest) searchProtocolFact()        {}
func (Site) searchSealedProjection()           {}
func (Row) searchSealedProjection()            {}
func (QueryPage) searchSealedProjection()      {}
func (Client) searchCapability()               {}
func (Server) searchCapability()               {}
func (Operation[R, S]) searchCapability()      {}
func (ServiceAccountSource) searchCapability() {}
func (queryWire) searchInternalFlow()          {}
func (filterGroup) searchInternalFlow()        {}
func (filterWire) searchInternalFlow()         {}
func (pageWire) searchInternalFlow()           {}
func (metadataWire) searchInternalFlow()       {}
func (rowWire) searchInternalFlow()            {}
func (siteWire) searchInternalFlow()           {}
func (rowKey) searchInternalFlow()             {}
func (providerRead) searchInternalFlow()       {}
func (responseBuffer) searchInternalFlow()     {}
func (faultWire) searchInternalFlow()          {}
func (faultDetail) searchInternalFlow()        {}
func (faultReason) searchInternalFlow()        {}

var (
	_ protocolFact      = Property{}
	_ protocolFact      = PageURL{}
	_ protocolFact      = QueryText{}
	_ protocolFact      = Dimensions{}
	_ protocolFact      = DateRange{}
	_ protocolFact      = ExactFilters{}
	_ protocolFact      = PageWindow{}
	_ protocolFact      = QueryRequest{}
	_ protocolFact      = SiteRequest{}
	_ sealedProjection  = Site{}
	_ sealedProjection  = Row{}
	_ sealedProjection  = QueryPage{}
	_ capabilityWrapper = Client{}
	_ capabilityWrapper = Server{}
	_ capabilityWrapper = Operation[QueryRequest, QueryPage]{}
	_ capabilityWrapper = ServiceAccountSource{}
	_ internalFlow      = queryWire{}
	_ internalFlow      = filterGroup{}
	_ internalFlow      = filterWire{}
	_ internalFlow      = pageWire{}
	_ internalFlow      = metadataWire{}
	_ internalFlow      = rowWire{}
	_ internalFlow      = siteWire{}
	_ internalFlow      = rowKey{}
	_ internalFlow      = providerRead{}
	_ internalFlow      = responseBuffer{}
	_ internalFlow      = faultWire{}
	_ internalFlow      = faultDetail{}
	_ internalFlow      = faultReason{}
)
