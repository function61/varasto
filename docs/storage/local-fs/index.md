Conceptual overview
-------------------

Create one volume in Varasto for each disk you want to use with Varasto.

![](architecture.png)


Which filesystem to store Varasto data on top of?
-------------------------------------------------

Varasto is not a filesystem in the traditional sense, even though it does very similar things.
Varasto only needs to write files and directories under a directory that you choose - that's it.

Varasto's local disk storage works with any filesystem that your OS supports. Use
whichever one you like! Our recommendations:

| OS      | Recommended FS |
|---------|----------------|
| Linux   | ext4           |
| Windows | NTFS           |
| Mac     | Whichever is the default |

Rationale: basically whichever one is the current safe choice without paying too much
overhead with extra features.

!!! info "Why not a safer filesystem?"
	Read: [But is ext4 / NTFS safe for my precious data?](#but-is-ext4-ntfs-safe-for-my-precious-data)


Creating & mounting a volume
----------------------------

Create a volume in Varasto which is basically just its name and a quota. The UI has
helpful advice.

I chose `Fry` for my volume name.

!!! tip
	Read: [Naming your volumes](../naming-your-volumes.md)

In this example I'm using Linux, and I have a dedicated partition at `/mnt/fry`.

We could have Varasto place its data at the root of the partition, but it's a good idea to
create a directory under which Varasto places its data, so that if/when any non-Varasto
files are placed on the partition, you know exactly which are Varasto's files.

I recommend naming the data directory `varasto-<volume name>` to be super clear.

Now we are ready to mount that directory as volume in Varasto! From Varasto choose
`Fry > Mount local volume`. Enter as path: `/mnt/fry/varasto-fry`.

!!! tip
	The directory will be created at mount-time if it does not exist (but for safety only
	if the volume is mounted for the first time).

That's it! Now that the volume is mounted, Varasto can write files there.


Adding new disk to Varasto
--------------------------

These instructions are for Linux. You can do the same on easily Windows, but you'll have to improvise.

NOTE: Many of the commands might need `$ sudo` prefix.


### Partition your drive

If your drive isn't already partitioned (or you want to inspect the partition table):

```bash
fdisk /dev/sdX
```

(FIXME: you probably need to use gdisk, since fdisk by default tried to give me partition with 2 TB size for a 16+ TB disk:
https://www.cyberciti.biz/tips/fdisk-unable-to-create-partition-greater-2tb.html )

While you could in theory use the full block device without partitioning if all you need
is a single partition, it might be a good idea to partition anyway to have less exotic setup.
Recovery situations are always easier the more standard your setup is.


### Format the partition for ext4

```bash
mkfs.ext4 -L wernstrom -m 1 /dev/sdX1
```

The `-m` sets [reserved blocks](https://wiki.archlinux.org/index.php/Ext4#Reserved_blocks)
to `1 %` instead of the default (5 %). The default would leave quite a lot of space
unusable for larger drives.

TODO: openable why-section

Reserved blocks mechanism doesn't benefit Varasto-managed partitions because
the mechanism is designed for quite different use case.


### Make a mount point for the drive

Linux needs an empty directory as a placeholder for a mount point.

```bash
$ mkdir /mnt/varasto/wernstrom
```


### Add volume to fstab for automatic mounting on reboots

```bash
$ vim /etc/fstab
```

Let's assume you already have a volume named `amy`. You're now adding `wernstrom`. The
lines now look like this:

```
LABEL=amy            /mnt/varasto/amy        ext4 defaults,nofail,noatime  0  1
LABEL=wernstrom      /mnt/varasto/wernstrom  ext4 defaults,nofail,noatime  0  1
```

OR create systemd mount unit at `/etc/systemd/system/mnt-varasto-mother\x2dguardian.mount`
(NOTE: when giving path in shell the `\` needs to be escaped i.e. `\\`. or you could just not use dashes like I did..):

```
[Mount]
What=LABEL=mother-guardian
Where=/mnt/varasto/mother-guardian
Options=defaults,nofail,noatime

[Install]
WantedBy=multi-user.target
```

Then:

```bash
sudo systemctl enable --now mnt-varasto-mother\\x2dguardian.mount
```

(NOTE: this will auto-create mount point)


### Mount the new partition

Currently, your block device partition is not mounted:

```console
$ lsblk
sdn                   8:208  0  10,9T  0 disk
└─sdn1                8:209  0  10,9T  0 part
```

You can either restart your system to see that the auto-mounting (`/etc/fstab`) works, or
you can trigger a command to mount all the `fstab-mentioned` partitions now:


```console
$ mount --all
$ lsblk
sdn                   8:208  0  10,9T  0 disk
└─sdn1                8:209  0  10,9T  0 part /mnt/varasto/wernstrom
```

Decide quota for Varasto
------------------------

Varasto allows you to manage quota for each volume. Find out how much space your partition has:

```console
$ df --block-size=1 /mnt/varasto/wernstrom
Filesystem          1B-blocks          Used      Available Use% Mounted on
/dev/sdn1      11904442871808  128673338328 11775769533480   1% /mnt/varasto/wernstrom
```

The output is in bytes. In Varasto you enter quota in MiB.

My volume after formatting has 10.71... TiB free, so I will round that down a bit and use
11010048 MiB (10.5 TiB = 11010048 / 1024 / 1024) as my quota. I can increase the quota later.


Do I need a dedicated partition for Varasto volume?
---------------------------------------------------

No, but it's cleaner to dedicate a partition for a Varasto volume.

If you use the same partition for Varasto and other use, it's difficult to define the
quota you want for your Varasto data if you don't know in the long term how much space is
left for Varasto to actually use.

If you want to just test Varasto, by all means just make a directory for Varasto in your
existing partition and start testing! If you like it and want to keep using it, you can
easily move the data later to a separate partition/disk without reinstalling Varasto.


But is ext4 / NTFS safe for my precious data?
---------------------------------------------

| OS      | "Unsafe" FS | "Safer" FS |
|---------|-------------|------------|
| Linux   | ext4        | ZFS, Btrfs |
| Windows | NTFS        | ReFS       |

There are "safer" alternatives to `ext4` and `NTFS`. While you can use those, we don't
recommend them because they have overheads like:

- integrity verification
- configurable replication
- file compression
- and maybe even encryption

Varasto already implements these! You'd pay the overhead twice and get additional complexity
without gaining anything.

!!! tip
    Varasto builds safety on top of unsafe filesystems.


Tips and tricks on operating HDDs
---------------------------------

If you encounter blobs that fail integrity checks and you wish check how broken they are, you can compare health and unhealthy replicas:

https://github.com/function61/varasto/issues/269

you can use `$ cmp --verbose $GOOD_FILE $BAD_FILE` to list out any changes (beware the changed bytes are reported in octal format some silly reason)

from my experience I've found that usually it's a single bit flip from 1 -> 0 in the whole file.

If you just want to compare the CRC32 see [this ticket](https://github.com/function61/varasto/issues/269)


More details for nerds
----------------------

When Varasto mounts a volume for the first time, it writes the volume ID in a "volume descriptor" file:

```console
$ tree /mnt/fry/varasto-fry
`-- 0
    `-- 00
        `-- 0000000000000000000000000000000000000000000000000
```

We can inspect its content:

```console
$ cat /mnt/fry/varasto-fry/0/00/0000000000000000000000000000000000000000000000000
{
    "volume_uuid": "VaLnZHPzHaY"
}
```

This is the only file that Varasto writes there in un-encrypted form. This file is used
to ensure that you don't accidentally mount the wrong volume's files (which could have
disastrous consequences because that would mess up bookkeeping).

When I add content in Varasto, more files will appear in the above hierarchy:

```console
$ tree /mnt/fry/varasto-fry
|-- 0
|   `-- 00
|       `-- 0000000000000000000000000000000000000000000000000
`-- p
    `-- g5
        `-- dt8hr0to76a4236tmtuaaer6qith92crjir214snsihdlfmu0
```

!!! info
	The reason Varasto creates subdirectories is so that we won't end up having too many
	files in any one directory (most filesystems would slow down).

Each filename is a hash of its content (except the volume descriptor). Read more about
[our Content-Addressable-Storage](../../concepts-ideas-architecture/index.md#content-addressable-storage)
("CAS").

This same CAS-concept is used for all Varasto blob drivers like cloud disks, but some
details may vary - e.g. most cloud drivers tend not to benefit from a subdirectory
structure due to how their service is architected.
