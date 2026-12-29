package game

type Card3021011OverlordSanction struct{ AlwaysActive }

func (Card3021011OverlordSanction) ID() string { return "3021011" }

func (Card3021011OverlordSanction) Name() string { return "统御者的制裁" }

func (Card3021011OverlordSanction) PaymentConstraint(_ *CardInstance, purpose paymentPurpose, _ map[string]int) PaymentConstraint {
	if purpose == paymentPurposeLearn || purpose == paymentPurposeUse {
		return PaymentConstraint{StrictCost: singleElementCost}
	}
	return PaymentConstraint{}
}
