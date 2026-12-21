package update

// sglabs only, while devices still run builds from before the custom name (update.ownerKey and
// update.ownerURL): those check a signature over the old domain, so the controller signs over it until
// every device runs a build from after the rename (techo5ctl.firmware legacy-signature). A build of
// this branch takes either, so it installs from a controller signing the old way and from one signing
// the new. Drop this file, and verifyCustom for a plain verify, once the controller signs the new way.
const legacyOwnerDomain = "TECHO5 owner manifest v1\n"

// verifyCustom is the custom server's signature over CustomDomain, or over legacyOwnerDomain.
func verifyCustom(body, sig []byte) error {
	err := verify(append([]byte(CustomDomain), body...), sig, customKey)
	if err == nil {
		return nil
	}
	if verify(append([]byte(legacyOwnerDomain), body...), sig, customKey) == nil {
		return nil
	}
	return err
}
