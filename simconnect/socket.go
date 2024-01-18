package simconnect

func (s *Handler) read(b []byte) (n int, err error) {
	if len(b) < rxHeaderLen {
		return 0, ErrMsgTooLong
	}

	if n, err = s.socket.Read(b[:rxHeaderLen]); err != nil {
		return n, err
	}
	if n == 0 {
		return 0, nil
	}
	if n != rxHeaderLen {
		return n, ErrInvalidHeader
	}

	msg := Message(b)
	if len(b) < int(msg.Size()) {
		return n, ErrMsgTooLong
	}

	if n, err = s.socket.Read(b[rxHeaderLen:msg.Size()]); err != nil {
		return n, err
	}

	if n+rxHeaderLen != int(msg.Size()) {
		return n, ErrInvalidMessage
	}
	msg = Message(b[:msg.Size()])
	return int(msg.Size()), nil
}

func (s *Handler) write(b []byte) (n int, err error) {
	msg := Message(b)
	if len(b) < txHeaderLen || msg.Size() != uint32(len(b)) {
		return 0, ErrInvalidLen
	}
	return s.socket.Write(msg)
}
