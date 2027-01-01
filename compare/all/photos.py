"""Fetches CC0 photos of the Smithsonian's National Zoo and saves them as web photos (JPEG 4:2:0, quality 85)."""
import io, os, sys, urllib.request
from PIL import Image

NAMES = """NZP-20020227-4699JC
NZP-20070831-073MM
NZP-20090127-1095MM
NZP-20100618-058MM
NZP-20110506-034MM
NZP-20121218-8149BS
NZP-20140817-6940RG
NZP-20160204-018CTW
NZP-20160223-033CTW
NZP-20160804-025GM-000001
NZP-20180608-137SB
NZP-20180807-159SB
NZP-20181114-8809SB
NZP-20190612_070CPM-000001
NZP-20190802_008RP
NZP-20190905_062CPM
NZP-20190912_074SB
NZP-20190917_030SB
NZP-20191021_041SB
NZP-20191024_026SB
NZP-20191108_001RP-000002
NZP-20191126_005RP
NZP-20191212_011RP
NZP-20200110_012RP""".split()
URL = "https://smithsonian-open-access.s3-us-west-2.amazonaws.com/media/nzp/%s.jpg"
os.makedirs(sys.argv[1], exist_ok=True)
for i, name in enumerate(NAMES):
    photo = Image.open(io.BytesIO(urllib.request.urlopen(URL % name, timeout=60).read())).convert("RGB")
    photo.save(f"{sys.argv[1]}/{i:02d}.jpg", quality=85, subsampling=2)
