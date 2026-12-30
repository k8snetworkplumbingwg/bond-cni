package util

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net"

	"github.com/containernetworking/plugins/pkg/netlinksafe"
	"github.com/vishvananda/netlink"
)

const (
	standardEthernetMTU = 1500
	defaultMTU          = standardEthernetMTU
	minMtuIpv4Packet    = 68
)

func ValidateMTU(slaveLinks []netlink.Link, mtu int) error {
	// if not specified set MTU to default
	if mtu == 0 {
		mtu = defaultMTU
	}

	if mtu < minMtuIpv4Packet {
		return fmt.Errorf("invalid bond MTU value (%+v), should be 68 or bigger", mtu)
	}
	netHandle, err := netlinksafe.NewHandle()
	if err != nil {
		return fmt.Errorf("failed to create a new handle, error: %+v", err)
	}
	defer netHandle.Close()

	// handle the nics like macvlan, ipvlan, etc..
	for _, link := range slaveLinks {
		if mtu > link.Attrs().MTU {
			return fmt.Errorf("invalid MTU (%+v). The requested MTU for bond is bigger than that of the slave link (%+v), slave MTU (%+v)", mtu, link.Attrs().Name, link.Attrs().MTU)
		}
	}

	pfLinks, err := netHandle.LinkList()
	if err != nil {
		return fmt.Errorf("failed to lookup physical functions links, error: %+v", err)
	}
	for _, pfLink := range pfLinks {
		vritualFunctions := pfLink.Attrs().Vfs
		if len(vritualFunctions) == 0 {
			continue
		}
		for _, vf := range vritualFunctions {
			for _, vfLink := range slaveLinks {
				if bytes.Equal(vf.Mac, vfLink.Attrs().HardwareAddr) {
					if mtu > pfLink.Attrs().MTU {
						return fmt.Errorf("invalid MTU (%+v). The requested MTU for bond is bigger than that of the physical function (%+v) owning the slave link (%+v)", mtu, pfLink.Attrs().Name, pfLink.Attrs().MTU)
					}
				}
			}
		}
	}
	return nil
}

func HandleMacDuplicates(linkObjectsToBond []netlink.Link, netNsHandle *netlinksafe.Handle) error {
	macsInUse := []string{}
	var err error
	for _, link := range linkObjectsToBond {
		linkMac := link.Attrs().HardwareAddr.String()
		if isMacDuplicated(linkMac, macsInUse) {
			linkMac, err = updateDuplicateMac(link, netNsHandle, macsInUse)
			if err != nil {
				return err
			}
		}
		macsInUse = append(macsInUse, linkMac)
	}
	return nil
}

func isMacDuplicated(mac string, macsInUse []string) bool {
	for _, usedMac := range macsInUse {
		if mac == usedMac {
			return true
		}
	}
	return false
}

func updateDuplicateMac(link netlink.Link, netNsHandle *netlinksafe.Handle, macsInUse []string) (string, error) {
	newMac, err := generateUnusedMac(macsInUse)
	if err != nil {
		return "", err
	}
	err = netNsHandle.LinkSetHardwareAddr(link, newMac)
	if err != nil {
		return "", fmt.Errorf("failed to set mac address (%+v) on link (%+v), error: %+v", newMac, link.Attrs().Name, err)
	}
	return newMac.String(), nil
}

func generateUnusedMac(macsInUse []string) (net.HardwareAddr, error) {
	for {
		newMac, err := randomMac()
		if err != nil {
			return nil, err
		}
		if !isMacDuplicated(newMac.String(), macsInUse) {
			return newMac, nil
		}
	}
}

// randomMac returns a random locally administered unicast mac address.
func randomMac() (net.HardwareAddr, error) {
	mac := make(net.HardwareAddr, 6)
	if _, err := rand.Read(mac[1:]); err != nil {
		return nil, err
	}
	mac[0] = 0x02
	return mac, nil
}
