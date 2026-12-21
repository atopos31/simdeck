package euicc

import "encoding/json"

// ProfileState matches enum es10c_profile_state.
type ProfileState int

const (
	ProfileStateNull      ProfileState = -1
	ProfileStateDisabled  ProfileState = 0
	ProfileStateEnabled   ProfileState = 1
	ProfileStateUndefined ProfileState = 255
)

func (s ProfileState) String() string {
	switch s {
	case ProfileStateNull:
		return ""
	case ProfileStateDisabled:
		return "disabled"
	case ProfileStateEnabled:
		return "enabled"
	case ProfileStateUndefined:
		return "unknown"
	default:
		return "(no_str_available)"
	}
}

func (s ProfileState) MarshalJSON() ([]byte, error) {
	if s == ProfileStateNull {
		return []byte("null"), nil
	}
	return json.Marshal(s.String())
}

// ProfileClass matches enum es10c_profile_class.
type ProfileClass int

const (
	ProfileClassNull         ProfileClass = -1
	ProfileClassTest         ProfileClass = 0
	ProfileClassProvisioning ProfileClass = 1
	ProfileClassOperational  ProfileClass = 2
	ProfileClassUndefined    ProfileClass = 255
)

func (c ProfileClass) String() string {
	switch c {
	case ProfileClassNull:
		return ""
	case ProfileClassTest:
		return "test"
	case ProfileClassProvisioning:
		return "provisioning"
	case ProfileClassOperational:
		return "operational"
	case ProfileClassUndefined:
		return "unknown"
	default:
		return "(no_str_available)"
	}
}

func (c ProfileClass) MarshalJSON() ([]byte, error) {
	if c == ProfileClassNull {
		return []byte("null"), nil
	}
	return json.Marshal(c.String())
}

// IconType matches enum es10c_icon_type.
type IconType int

const (
	IconTypeNull      IconType = -1
	IconTypeJPEG      IconType = 0
	IconTypePNG       IconType = 1
	IconTypeUndefined IconType = 255
)

func (t IconType) String() string {
	switch t {
	case IconTypeNull:
		return ""
	case IconTypeJPEG:
		return "jpeg"
	case IconTypePNG:
		return "png"
	case IconTypeUndefined:
		return "unknown"
	default:
		return "(no_str_available)"
	}
}

func (t IconType) MarshalJSON() ([]byte, error) {
	if t == IconTypeNull {
		return []byte("null"), nil
	}
	return json.Marshal(t.String())
}

// ProfileManagementOperation matches enum es10b_profile_management_operation.
type ProfileManagementOperation int

const (
	ProfileOpNull      ProfileManagementOperation = -1
	ProfileOpInstall   ProfileManagementOperation = 0x80
	ProfileOpEnable    ProfileManagementOperation = 0x40
	ProfileOpDisable   ProfileManagementOperation = 0x20
	ProfileOpDelete    ProfileManagementOperation = 0x10
	ProfileOpUndefined ProfileManagementOperation = 0xFF
)

func (op ProfileManagementOperation) String() string {
	switch op {
	case ProfileOpNull:
		return ""
	case ProfileOpInstall:
		return "install"
	case ProfileOpEnable:
		return "enable"
	case ProfileOpDisable:
		return "disable"
	case ProfileOpDelete:
		return "delete"
	case ProfileOpUndefined:
		return "unknown"
	default:
		return "(no_str_available)"
	}
}

func (op ProfileManagementOperation) MarshalJSON() ([]byte, error) {
	if op == ProfileOpNull {
		return []byte("null"), nil
	}
	return json.Marshal(op.String())
}

// BppCommandID matches enum es10b_bpp_command_id.
type BppCommandID int

const (
	BppCommandInitialiseSecureChannel BppCommandID = 0
	BppCommandConfigureISDP           BppCommandID = 1
	BppCommandStoreMetadata           BppCommandID = 2
	BppCommandStoreMetadata2          BppCommandID = 3
	BppCommandReplaceSessionKeys      BppCommandID = 4
	BppCommandLoadProfileElements     BppCommandID = 5
	BppCommandUndefined               BppCommandID = 0xFF
)

func (id BppCommandID) String() string {
	switch id {
	case BppCommandInitialiseSecureChannel:
		return "initialise_secure_channel"
	case BppCommandConfigureISDP:
		return "configure_isdp"
	case BppCommandStoreMetadata:
		return "store_metadata"
	case BppCommandStoreMetadata2:
		return "store_metadata2"
	case BppCommandReplaceSessionKeys:
		return "replace_session_keys"
	case BppCommandLoadProfileElements:
		return "load_profile_elements"
	case BppCommandUndefined:
		return "unknown"
	default:
		return "(no_str_available)"
	}
}

func (id BppCommandID) MarshalJSON() ([]byte, error) {
	return json.Marshal(id.String())
}

// ErrorReason matches enum es10b_error_reason.
type ErrorReason int

const (
	ErrorReasonIncorrectInputValues            ErrorReason = 1
	ErrorReasonInvalidSignature                ErrorReason = 2
	ErrorReasonInvalidTransactionID            ErrorReason = 3
	ErrorReasonUnsupportedCRTValues            ErrorReason = 4
	ErrorReasonUnsupportedRemoteOperationType  ErrorReason = 5
	ErrorReasonUnsupportedProfileClass         ErrorReason = 6
	ErrorReasonSCP03TStructureError            ErrorReason = 7
	ErrorReasonSCP03TSecurityError             ErrorReason = 8
	ErrorReasonICCIDAlreadyExistsOnEUICC       ErrorReason = 9
	ErrorReasonInsufficientMemoryForProfile    ErrorReason = 10
	ErrorReasonInterruption                    ErrorReason = 11
	ErrorReasonPEProcessingError               ErrorReason = 12
	ErrorReasonDataMismatch                    ErrorReason = 13
	ErrorReasonICCIDMismatch                   ErrorReason = 13
	ErrorReasonTestProfileInvalidNAAKey        ErrorReason = 14
	ErrorReasonPPRNotAllowed                   ErrorReason = 15
	ErrorReasonUnknownError                    ErrorReason = 127
	ErrorReasonUndefined                       ErrorReason = 0xFF
)

func (r ErrorReason) String() string {
	switch r {
	case ErrorReasonIncorrectInputValues:
		return "incorrect_input_values"
	case ErrorReasonInvalidSignature:
		return "invalid_signature"
	case ErrorReasonInvalidTransactionID:
		return "invalid_transaction_id"
	case ErrorReasonUnsupportedCRTValues:
		return "unsupported_crt_values"
	case ErrorReasonUnsupportedRemoteOperationType:
		return "unsupported_remote_operation_type"
	case ErrorReasonUnsupportedProfileClass:
		return "unsupported_profile_class"
	case ErrorReasonSCP03TStructureError:
		return "scp03t_structure_error"
	case ErrorReasonSCP03TSecurityError:
		return "scp03t_security_error"
	case ErrorReasonICCIDAlreadyExistsOnEUICC:
		return "install_failed_due_to_iccid_already_exists_on_euicc"
	case ErrorReasonInsufficientMemoryForProfile:
		return "install_failed_due_to_insufficient_memory_for_profile"
	case ErrorReasonInterruption:
		return "install_failed_due_to_interruption"
	case ErrorReasonPEProcessingError:
		return "install_failed_due_to_pe_processing_error"
	case ErrorReasonDataMismatch:
		return "install_failed_due_to_data_mismatch"
	case ErrorReasonTestProfileInvalidNAAKey:
		return "test_profile_install_failed_due_to_invalid_naa_key"
	case ErrorReasonPPRNotAllowed:
		return "ppr_not_allowed"
	case ErrorReasonUnknownError:
		return "install_failed_due_to_unknown_error"
	case ErrorReasonUndefined:
		return "unknown"
	default:
		return "(no_str_available)"
	}
}

func (r ErrorReason) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.String())
}

// CancelSessionReason matches enum es10b_cancel_session_reason.
type CancelSessionReason uint64

const (
	CancelReasonEndUserRejection      CancelSessionReason = 0
	CancelReasonPostponed             CancelSessionReason = 1
	CancelReasonTimeout               CancelSessionReason = 2
	CancelReasonPPRNotAllowed         CancelSessionReason = 3
	CancelReasonMetadataMismatch      CancelSessionReason = 4
	CancelReasonLoadBPPExecutionError CancelSessionReason = 5
	CancelReasonUndefined             CancelSessionReason = 127
)
