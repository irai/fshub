package fs

type comRadioEvent struct {
	Radio    string
	swap     *KeySequence
	wholeInc *KeySequence
	wholeDec *KeySequence
	fractInc *KeySequence
	fractDec *KeySequence
}

var (
	com1Active = comRadioEvent{Radio: "com1", swap: &com1RadioSwap, wholeInc: &com1RadioWholeInc, wholeDec: &com1RadioWholeDec, fractInc: &com1RadioFractInc, fractDec: &com1RadioFractDec}
	com2Active = comRadioEvent{Radio: "com2", swap: &com2RadioSwap, wholeInc: &com2RadioWholeInc, wholeDec: &com2RadioWholeDec, fractInc: &com2RadioFractInc, fractDec: &com2RadioFractDec}
)
